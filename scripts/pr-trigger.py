"""When upstream Git adds new strings for translation (l10n), use --trigger
to run CI and refresh the build notification on each translation PR.
Use --trigger --no-check to force a new build if a recent run would
otherwise be skipped. PR numbers alone preview the /retest comment and
l10n.yml workflow_dispatch for PRs targeting master.
"""

import argparse
import re
import sys

from pr_tools import dispatch
from pr_tools.actions import (
    dispatch_target,
    live_master,
    poll,
    pr_tips,
    snapshot,
    validate_pr,
)
from pr_tools.common import (
    Error,
    InvalidJSON,
    api,
    create_comment,
    pr_number,
    repository,
)
from pr_tools.confirm import confirm
from pr_tools.report import (
    TriggerReport,
    check_status,
    comment_note,
    preview,
    report_check,
)
from pr_tools.restore import RecoveryError, close_and_reopen
from pr_tools.runs import DEFAULT_MAX_AGE, CheckBatch, decide


def duration(value):
    match = re.fullmatch(r"([0-9]+)([smhd]?)", value)
    if not match:
        raise argparse.ArgumentTypeError(
            "expected whole minutes or a duration in s, m, h or d"
        )
    digits, unit = match.groups()
    try:
        seconds = int(digits) * {"": 60, "s": 1, "m": 60, "h": 3600, "d": 86400}[unit]
        # Converting the product back to decimal may exceed Python's digit limit.
        str(seconds)
    except (ValueError, OverflowError):
        raise argparse.ArgumentTypeError("duration too large") from None
    return seconds


def confirm_target(repo, number, body, legacy):
    try:
        accepted = confirm(
            body,
            f"{'Close and reopen' if legacy else 'Dispatch l10n.yml for'} {repo} #{number}?",
            default_yes=True,
        )
        if accepted is None:
            raise Error("end of input on terminal")
        return accepted
    except OSError:
        raise Error("cannot confirm on terminal") from None


def dispatch_snapshot(repo, number, max_age):
    pr, snap = snapshot(repo, number, max_age=max_age, writing=False)
    snap.master = live_master(repo)
    return pr, snap


def prepare(repo, number, args, report):
    if args.trigger:
        report.begin(repo, number, args)
    if not args.yes:
        report.start(f"Reading PR #{number}")
    if not args.trigger:
        return validate_pr(repo, number, api(repo, f"pulls/{number}")), None
    if not args.use_close_reopen:
        if args.no_check:
            return dispatch_target(repo, number)
        return dispatch_snapshot(repo, number, args.max_age)
    if args.no_check and not args.yes:
        return validate_pr(repo, number, api(repo, f"pulls/{number}")), None
    return snapshot(
        repo,
        number,
        history=not args.no_check,
        max_age=args.max_age,
        writing=args.yes,
    )


def revalidate(repo, number, target, previous, max_age):
    _, current = snapshot(
        repo, number, history=previous is not None, max_age=max_age, writing=True
    )
    if previous is not None and current.workflow != previous.workflow:
        raise Error("confirmed workflow changed")
    if (current.master, current.source) != target:
        raise Error("confirmed target changed")
    return current


def process(repo, number, args, report, batch):
    comment = None
    stage = "preflight"
    try:
        if batch is not None:
            report.start(f"Reading PR #{number}")
            snap, decision = batch.check(number)
            report.finish()
            return report_check(snap, decision)
        pr, snap = prepare(repo, number, args, report)
        report.finish()
        if not args.trigger:
            target = pr_tips(pr)
            if not args.use_close_reopen:
                target = live_master(repo), target[1]
            print(
                preview(pr, repo, number, target, report.pretty, args),
                end="\n\n",
                flush=True,
            )
            return 0
        if not args.no_check and report.skip(snap, decide(snap, args.max_age)):
            return 0
        legacy = args.use_close_reopen
        for _ in range(3):
            target = pr_tips(pr) if legacy else (snap.master, snap.source)
            if not args.yes:
                stage = "confirmation"
                if not confirm_target(
                    repo,
                    number,
                    preview(pr, repo, number, target, report.pretty, args),
                    legacy,
                ):
                    report.declined(repo, number)
                    return 0
                stage = "revalidation"
                report.start(
                    "[1/4] Checking PR state" if legacy else "[1/3] Checking PR state"
                )
                if legacy:
                    snap = revalidate(repo, number, target, snap, args.max_age)
                elif not args.no_check:
                    previous = snap
                    pr, snap = dispatch_snapshot(repo, number, args.max_age)
                    if snap.workflow != previous.workflow:
                        raise Error("confirmed workflow changed")
                decision = None if args.no_check else decide(snap, args.max_age)
                if legacy or (decision and decision.skip):
                    report.finish()
                if decision and report.skip(snap, decision, recheck=True):
                    return 0
            if legacy:
                break
            stage = "revalidation"
            pr, current = dispatch_target(repo, number)
            if current.workflow != snap.workflow:
                raise Error("confirmed workflow changed")
            if current.master != target[0]:
                raise Error(
                    f"master changed from {target[0]} to {current.master}. Retry to review the new base"
                )
            if current.source[:2] != target[1][:2]:
                raise Error("confirmed target changed")
            report.finish()
            if current.source == target[1] and snap.source == current.source:
                snap = current
                break
            if args.no_check:
                snap = current
            else:
                pr, snap = dispatch_snapshot(repo, number, args.max_age)
                if snap.workflow != current.workflow:
                    raise Error("confirmed workflow changed")
                if report.skip(snap, decide(snap, args.max_age), recheck=True):
                    return 0
        else:
            raise Error("PR kept changing, try again")

        report.start(
            f"[2/4] Closing PR #{number}" if legacy else "[2/3] Dispatching l10n.yml"
        )
        if not args.no_comment:
            stage = "comment failed or unconfirmed, trigger not attempted"
            try:
                comment = create_comment(repo, number, "/retest")
            except InvalidJSON as exc:
                # A 201 confirms creation even if the optional receipt is unusable.
                if exc.status != 201:
                    raise
                comment = {}
        if not legacy:
            stage = "dispatch request"
            run_id = dispatch.dispatch(snap)
            url = dispatch.url(repo, run_id)
            stage = f"run unconfirmed {url}"
            report.finish()
            report.start("[3/3] Verifying workflow run")
            base = dispatch.verify_run(snap, run_id)
            report.finish()
            if base != snap.master:
                print(
                    f"warning: master changed from {snap.master} to {base}. Recheck the report.",
                    file=sys.stderr,
                )
            report.success(snap, "dispatch", url, base=base)
            return 0
        stage = "close and reopen"
        if report.progress:
            reopened = close_and_reopen(repo, number, report.reopening)
        else:
            reopened = close_and_reopen(repo, number)
        stage = "PR restored, run unconfirmed"
        report.finish()
        report.start("[4/4] Waiting for workflow")
        mode, url = poll(snap, reopened)
        report.success(snap, mode, url)
        return 0
    except RecoveryError as exc:
        report.error(str(exc) + comment_note(repo, number, comment))
        return exc.exit_code
    except KeyboardInterrupt:
        detail = "interrupted"
        if stage == "dispatch request":
            detail += ", check Actions before retrying"
        report.error(
            f"{repo} #{number} {stage}: {detail}" + comment_note(repo, number, comment)
        )
        return 130
    except Exception as exc:
        reason = str(exc) if isinstance(exc, Error) else "unexpected failure"
        if args.trigger and stage == "preflight":
            stage = "build not triggered"
        report.error(
            f"{repo} #{number} {stage}: {reason}" + comment_note(repo, number, comment)
        )
        return 1


def main():
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
        epilog="Preview requires Pull requests read access. Checks also read Actions and Contents. "
        "Dispatch needs Actions write. Comments need Issues or Pull requests write. Close/reopen needs Pull requests write. "
        "If recovery fails, inspect the PR "
        "and reopen it manually with gh pr reopen NUMBER --repo OWNER/REPO if "
        "closed and unmerged. Verification does not wait for a passing build. "
        "A successful comment is immediately followed by the trigger request. Inspect Actions before retrying an uncertain dispatch. Verification has a 60-second deadline. "
        "History covers up to 100 runs per event. Automatic runs may have an unverified base. "
        "UNKNOWN may trigger duplicate builds. For unattended execution use "
        "--trigger --yes or force with --trigger --no-check --yes. "
        "Exit 0 on success, 3 for --check alone if all PRs can be skipped, "
        "1 on failure, 2 for invalid arguments, 130 on interrupt.",
    )
    parser.add_argument(
        "--trigger",
        action="store_true",
        help="confirm each PR on /dev/tty before triggering it. Enter confirms, n skips this PR, Ctrl+C stops the batch",
    )
    parser.add_argument(
        "--use-close-reopen",
        action="store_true",
        help="close and reopen instead of dispatching l10n.yml",
    )
    parser.add_argument(
        "--no-comment", action="store_true", help="omit the /retest comment"
    )
    history = parser.add_mutually_exclusive_group()
    history.add_argument(
        "--check",
        action="store_true",
        help="check PRs in parallel using a shared history window, or skip successful, failed, running or queued matches with --trigger (default for triggers)",
    )
    history.add_argument(
        "--no-check",
        action="store_true",
        help="force --trigger without checking history, still verifying the new run",
    )
    parser.add_argument(
        "--max-age",
        type=duration,
        metavar="DURATION",
        help="history window for --check or --trigger. Ignored with --no-check. "
        "Default 10 minutes (10, 10m or 600s). Examples: 30s, 2h, 1d. "
        "0 or 0s disables the age limit and may skip builds based on old runs",
    )
    parser.add_argument(
        "--yes", action="store_true", help="skip confirmation with --trigger"
    )
    parser.add_argument(
        "-q",
        "--quiet",
        action="store_true",
        help="with --trigger, print only new run URLs (keep confirmations and errors)",
    )
    parser.add_argument("PR", nargs="+", type=pr_number)
    args = parser.parse_args()
    if args.check and not args.trigger and (args.use_close_reopen or args.no_comment):
        parser.error("trigger options cannot be used with --check alone")
    if args.max_age is None:
        args.max_age = DEFAULT_MAX_AGE
    elif not (args.check or args.trigger):
        parser.error("--max-age requires --check or --trigger")
    if args.quiet and not args.trigger:
        parser.error("--quiet requires --trigger")
    if args.no_check and not args.trigger:
        parser.error("--no-check requires --trigger")
    if args.yes and not args.trigger:
        parser.error("--yes requires --trigger")
    try:
        repo = repository()
        if not args.trigger and not args.check:
            print(
                "Preview only. Use --trigger [--no-check] to trigger each PR.",
                file=sys.stderr,
            )
        numbers = dict.fromkeys(args.PR)
        report = TriggerReport(args)
        batch = (
            CheckBatch(repo, numbers, args.max_age)
            if args.check and not args.trigger
            else None
        )
        code = check_status(
            process(repo, number, args, report, batch) for number in numbers
        )
        if args.trigger:
            report.summary(len(numbers), code)
        return code
    except Error as exc:
        print(exc, file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    sys.exit(main())
