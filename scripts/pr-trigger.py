"""PR numbers alone now preview closing and reopening PRs targeting master."""

import argparse
import sys

from pr_tools.actions import poll, pr_tips, snapshot, trigger_baseline
from pr_tools.common import Error, api, pr_number, repository
from pr_tools.confirm import confirm
from pr_tools.report import TriggerReport, check_status, preview, report_check
from pr_tools.restore import RecoveryError, close_and_reopen
from pr_tools.runs import decide


def read_pr(repo, number):
    pr = api(repo, f"pulls/{number}")
    if (
        not isinstance(pr, dict)
        or type(pr.get("number")) is not int
        or pr["number"] != number
        or not isinstance(pr.get("base"), dict)
        or not isinstance(pr["base"].get("repo"), dict)
        or not isinstance(pr["base"]["repo"].get("full_name"), str)
        or pr["base"]["repo"]["full_name"].lower() != repo.lower()
    ):
        raise Error("could not verify the PR number and repository")
    if pr.get("merged") is True or pr.get("merged_at") is not None:
        raise Error("PR has already been merged")
    if pr.get("merged") is not False or pr.get("state") not in ("open", "closed"):
        raise Error("could not verify the PR state")
    if pr["state"] == "closed":
        raise Error("PR is closed and unmerged. Only open PRs can be triggered.")
    if pr["base"].get("ref") != "master":
        raise Error("PR does not target the master branch")
    return pr


def confirm_target(repo, number, body):
    try:
        if not confirm(body, f"Close and reopen {repo} #{number}?"):
            raise Error("cancelled")
    except OSError:
        raise Error("cannot confirm on terminal") from None


def prepare(repo, number, args, report):
    if args.trigger:
        report.begin(repo, number, args)
    if args.no_check and args.yes:
        return None, trigger_baseline(repo, number, read_pr)
    if not args.yes:
        report.start(f"Reading PR #{number}")
    pr = read_pr(repo, number)
    if args.no_check or not (args.trigger or args.check):
        return pr, None
    return pr, snapshot(repo, number, pr)


def revalidate(repo, number, target, previous):
    if previous is None:
        current = trigger_baseline(repo, number, read_pr)
    else:
        current = snapshot(repo, number, read_pr(repo, number))
        if current.workflow != previous.workflow:
            raise Error("confirmed workflow changed")
    if (current.master, current.source) != target:
        raise Error("confirmed target changed")
    return current


def process(repo, number, args, report):
    stage = "preflight"
    try:
        pr, snap = prepare(repo, number, args, report)
        report.finish()
        if not args.trigger:
            if args.check:
                return report_check(snap, decide(snap))
            print(
                preview(pr, repo, number, pr_tips(pr), report.pretty),
                end="\n\n",
                flush=True,
            )
            return 0
        if not args.no_check and report.skip(snap, decide(snap)):
            return 0
        if not args.yes:
            target = pr_tips(pr)
            stage = "confirmation"
            confirm_target(
                repo, number, preview(pr, repo, number, target, report.pretty)
            )
            stage = "revalidation"
            report.start("[1/4] Checking PR state")
            snap = revalidate(repo, number, target, snap)
            report.finish()
            if not args.no_check and report.skip(snap, decide(snap)):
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
        "History covers at most 100 runs. Matches within 10 minutes may skip a build. "
        "UNKNOWN may trigger duplicate builds. For unattended execution use "
        "--trigger --yes or force with --trigger --no-check --yes. "
        "Exit 0 on success, 3 for --check alone if all PRs can be skipped, "
        "1 on failure, 2 for invalid arguments, 130 on interrupt.",
    )
    parser.add_argument(
        "--trigger",
        action="store_true",
        help="confirm each PR on /dev/tty before closing and reopening it",
    )
    history = parser.add_mutually_exclusive_group()
    history.add_argument(
        "--check",
        action="store_true",
        help="report history without writing, or skip successful, running or queued matches up to 10 minutes old with --trigger (default for triggers)",
    )
    history.add_argument(
        "--no-check",
        action="store_true",
        help="force --trigger without checking history, still verifying the new run",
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
        code = check_status(process(repo, number, args, report) for number in numbers)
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
