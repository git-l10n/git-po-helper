"""When upstream Git adds new strings for translation (l10n), use --trigger
to run CI and refresh the build notification on each translation PR.
Use --trigger --no-check to force a new build if a recent run would
otherwise be skipped. PR numbers alone preview the /retest comment and
l10n-retest label for PRs targeting master.
"""

import argparse
import re
import sys

from pr_tools import labels
from pr_tools.actions import (
    poll,
    pr_tips,
    snapshot,
    validate_pr,
)
from pr_tools.common import (
    Error,
    api,
    create_comment,
    pr_number,
    repository,
)
from pr_tools.confirm import confirm
from pr_tools.duplicates import comment_url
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
            f"{'Close and reopen' if legacy else 'Add l10n-retest to'} {repo} #{number}?",
            default_yes=True,
        )
        if accepted is None:
            raise Error("end of input on terminal")
        return accepted
    except OSError:
        raise Error("cannot confirm on terminal") from None


def label_target(repo, number, args, report):
    previous = None
    approved_removal = False
    removed = False
    baselines = {}
    for attempt in range(5):
        pr, snap = snapshot(
            repo,
            number,
            history=not args.no_check,
            max_age=args.max_age,
            writing=True,
        )
        labels.eligible(repo, pr)
        # Run numbers are local to a workflow. A later read may omit a
        # known run, but must never make it eligible as a new request.
        prior = baselines.get(snap.workflow)
        if prior is not None:
            if snap.since < prior.since or snap.latest < prior.latest:
                raise Error("workflow baseline moved backwards, retry preflight")
            snap.ids.update(prior.ids)
        baselines[snap.workflow] = snap
        existing = labels.present(pr.get("labels"))
        report.finish()
        if not args.no_check and report.skip(
            snap, decide(snap, args.max_age), recheck=previous is not None
        ):
            return None
        labels.require_label(repo)
        target = snap.source, snap.workflow
        if removed:
            if previous != target or existing:
                raise Error(
                    "PR, workflow or label changed after cleanup. Check Actions before retrying"
                )
            return snap
        if previous == target and (not existing or approved_removal):
            if not existing:
                return snap
            report.stage = "removing l10n-retest"
            report.start("Removing existing l10n-retest")
            labels.remove(repo, number)
            report.finish()
            removed = True
            report.stage = "rechecking after label removal"
            report.start("Refreshing run baseline")
            continue
        if attempt >= 3:
            raise Error("PR or workflow kept changing, try again")
        report.stage = "confirmation"
        if not args.yes and not confirm_target(
            repo,
            number,
            preview(pr, repo, number, (snap.pr_base, snap.source), report.pretty, args),
            False,
        ):
            report.declined(repo, number)
            return None
        previous = target
        approved_removal = existing
        report.stage = "revalidation"
        report.start("[1/3] Rechecking PR state")
    return None


def legacy_target(repo, number, args, report):
    if args.no_check and not args.yes:
        pr = validate_pr(repo, number, api(repo, f"pulls/{number}"))
        snap = None
    else:
        pr, snap = snapshot(
            repo,
            number,
            history=not args.no_check,
            max_age=args.max_age,
            writing=args.yes,
        )
    labels.eligible(repo, pr)
    report.finish()
    if not args.no_check and report.skip(snap, decide(snap, args.max_age)):
        return None
    if args.yes:
        return snap
    target = pr_tips(pr)
    report.stage = "confirmation"
    if not confirm_target(
        repo, number, preview(pr, repo, number, target, report.pretty, args), True
    ):
        report.declined(repo, number)
        return None
    report.stage = "revalidation"
    report.start("[1/4] Checking PR state")
    snap = revalidate(repo, number, target[1], snap, args.max_age)
    report.finish()
    if not args.no_check and report.skip(
        snap, decide(snap, args.max_age), recheck=True
    ):
        return None
    return snap


def revalidate(repo, number, source, previous, max_age):
    pr, current = snapshot(
        repo, number, history=previous is not None, max_age=max_age, writing=True
    )
    labels.eligible(repo, pr)
    if previous is not None and current.workflow != previous.workflow:
        raise Error("confirmed workflow changed")
    if current.source != source:
        raise Error("confirmed target changed")
    return current


def post_retest(repo, number):
    receipt = create_comment(repo, number, "/retest")
    if not isinstance(receipt, dict):
        raise Error("invalid comment receipt")
    if type(receipt.get("id")) is not int or receipt["id"] <= 0:
        comment_url(repo, number, receipt.get("html_url"))
    return receipt


def process(repo, number, args, report, batch):
    comment = None
    report.stage = "build not triggered" if args.trigger else "preflight"
    try:
        if batch is not None:
            report.start(f"Reading PR #{number}")
            pr, snap = batch.snapshot(number)
            labels.eligible(repo, pr)
            existing = not args.use_close_reopen and labels.present(pr.get("labels"))
            decision = batch.decision(snap)
            report.finish()
            if existing:
                action = (
                    "leave unchanged"
                    if decision.skip
                    else "remove and re-add if triggered"
                )
                print(
                    f"{repo} #{number}: l10n-retest already present, {action}",
                    file=sys.stderr,
                )
            if args.check:
                return report_check(snap, decision)
            print(
                preview(
                    pr,
                    repo,
                    number,
                    (snap.pr_base, snap.source),
                    report.pretty,
                    args,
                    skip=decision.skip and existing,
                ),
                flush=True,
            )
            report_check(snap, decision)
            return 0

        legacy = args.use_close_reopen
        report.begin(repo, number, args)
        if not args.yes:
            report.start(f"Reading PR #{number}")
        prepare = legacy_target if legacy else label_target
        snap = prepare(repo, number, args, report)
        if snap is None:
            return 0
        if not legacy:
            report.start("[2/3] Adding l10n-retest")
            report.stage = "label request"
            warning = labels.add(repo, number)
            report.finish("UNCERTAIN" if warning else "OK")
            partial = False
            if warning:
                print(f"{repo} #{number}: {warning} No comment sent.", file=sys.stderr)
            elif not args.no_comment:
                report.stage = "label added, /retest comment unconfirmed"
                report.start("Posting /retest")
                try:
                    comment = post_retest(repo, number)
                except Error as exc:
                    partial = True
                    report.error(
                        f"{repo} #{number}: label added, /retest comment failed or unconfirmed: {exc}. Checking Actions."
                    )
                else:
                    report.finish()
            report.stage = "run unconfirmed, inspect Actions before retrying"
            report.start("[3/3] Locating label run")
            mode, url = poll(snap, label=True)
            report.success(snap, mode, url, partial=partial)
            return 1 if partial else 0
        if not args.no_comment:
            report.stage = "comment failed or unconfirmed, trigger not attempted"
            comment = post_retest(repo, number)
        report.start(f"[2/4] Closing PR #{number}")
        report.stage = "close and reopen"
        if report.progress:
            reopened = close_and_reopen(repo, number, report.reopening)
        else:
            reopened = close_and_reopen(repo, number)
        report.stage = "PR restored, run unconfirmed"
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
        if report.stage == "label request":
            detail += ", check Actions before retrying"
        report.error(
            f"{repo} #{number} {report.stage}: {detail}"
            + comment_note(repo, number, comment)
        )
        return 130
    except Exception as exc:
        reason = str(exc) if isinstance(exc, Error) else "unexpected failure"
        report.error(
            f"{repo} #{number} {report.stage}: {reason}"
            + comment_note(repo, number, comment)
        )
        return 1


def main():
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
        epilog="Preview and checks need PR and Actions read access. The master= field shows the PR base for reference only. "
        "Adding l10n-retest and commenting need Issues or Pull requests write. Close/reopen needs Pull requests write. "
        "If recovery fails, inspect the PR "
        "and reopen it manually with gh pr reopen NUMBER --repo OWNER/REPO if "
        "closed and unmerged. Verification does not wait for a passing build. "
        "Post /retest immediately after a confirmed label addition. A comment failure still verifies the run and exits 1. "
        "Inspect Actions before retrying an uncertain label request. Verification has a 60-second deadline. "
        "History covers up to 100 pull_request_target runs. Historical bases may be unverified. "
        "When a new check is needed, remove any existing l10n-retest before adding it. "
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
        help="close and reopen instead of adding l10n-retest",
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
        batch = CheckBatch(repo, numbers, args.max_age) if not args.trigger else None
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
