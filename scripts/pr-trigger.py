"""When upstream Git adds new strings for translation (l10n), use --trigger
to run CI and refresh the build notification on each translation PR.
Use --trigger --no-check to force a new build if a recent run would
otherwise be skipped. PR numbers alone preview closing and reopening PRs
targeting master.
"""

import argparse
import re
import sys

from pr_tools.actions import poll, pr_tips, snapshot, validate_pr
from pr_tools.common import Error, api, pr_number, repository
from pr_tools.confirm import confirm
from pr_tools.report import TriggerReport, check_status, preview, report_check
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


def confirm_target(repo, number, body):
    try:
        accepted = confirm(
            body, f"Close and reopen {repo} #{number}?", default_yes=True
        )
        if accepted is None:
            raise Error("end of input on terminal")
        return accepted
    except OSError:
        raise Error("cannot confirm on terminal") from None


def prepare(repo, number, args, report):
    if args.trigger:
        report.begin(repo, number, args)
    if not args.yes:
        report.start(f"Reading PR #{number}")
    if not args.trigger or (args.no_check and not args.yes):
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
            print(
                preview(pr, repo, number, pr_tips(pr), report.pretty),
                end="\n\n",
                flush=True,
            )
            return 0
        if not args.no_check and report.skip(snap, decide(snap, args.max_age)):
            return 0
        if not args.yes:
            target = pr_tips(pr)
            stage = "confirmation"
            if not confirm_target(
                repo, number, preview(pr, repo, number, target, report.pretty)
            ):
                report.declined(repo, number)
                return 0
            stage = "revalidation"
            report.start("[1/4] Checking PR state")
            snap = revalidate(repo, number, target, snap, args.max_age)
            report.finish()
            if not args.no_check and report.skip(
                snap, decide(snap, args.max_age), recheck=True
            ):
                return 0
        stage = "close and reopen"
        report.start(f"[2/4] Closing PR #{number}")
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
        report.error(exc)
        return exc.exit_code
    except KeyboardInterrupt:
        report.error(f"{repo} #{number} {stage}: interrupted")
        return 130
    except Exception as exc:
        reason = str(exc) if isinstance(exc, Error) else "unexpected failure"
        if args.trigger and stage == "preflight":
            stage = "build not triggered"
        report.error(f"{repo} #{number} {stage}: {reason}")
        return 1


def main():
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
        epilog="Preview requires Pull requests read access. Checks also read Actions and Contents. "
        "Triggering also requires PR write access and leaves events in PR history. "
        "If recovery fails, inspect the PR "
        "and reopen it manually with gh pr reopen NUMBER --repo OWNER/REPO if "
        "closed and unmerged. Verification does not wait for a passing build. "
        "After reopening, the master check and first run query overlap. Verification has a 60-second deadline. "
        "With history enabled, confirmation starts four parallel reads and checks the workflow ID again. "
        "History covers at most 100 runs. History ignores changes to master. "
        "UNKNOWN may trigger duplicate builds. For unattended execution use "
        "--trigger --yes or force with --trigger --no-check --yes. "
        "Exit 0 on success, 3 for --check alone if all PRs can be skipped, "
        "1 on failure, 2 for invalid arguments, 130 on interrupt.",
    )
    parser.add_argument(
        "--trigger",
        action="store_true",
        help="confirm each PR on /dev/tty before closing and reopening it. Enter confirms, n skips this PR, Ctrl+C stops the batch",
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
                "Preview only. Use --trigger [--no-check] to close and reopen each PR.",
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
