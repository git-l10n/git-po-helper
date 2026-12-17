"""PR numbers alone now preview closing and reopening PRs targeting master."""

import argparse
import sys

from pr_tools.actions import poll, snapshot
from pr_tools.common import Error, api, pr_number, repository
from pr_tools.confirm import confirm
from pr_tools.restore import RecoveryError, close_and_reopen


def preflight(repo, number):
    pr = api(repo, f"pulls/{number}")
    if (
        not isinstance(pr, dict)
        or type(pr.get("number")) is not int
        or pr["number"] != number
        or pr.get("state") != "open"
        or pr.get("merged") is not False
        or pr.get("merged_at") is not None
        or not isinstance(pr.get("base"), dict)
        or not isinstance(pr["base"].get("repo"), dict)
        or not isinstance(pr["base"]["repo"].get("full_name"), str)
        or pr["base"]["repo"]["full_name"].lower() != repo.lower()
        or pr["base"].get("ref") != "master"
    ):
        raise Error("expected an open, unmerged PR targeting master")
    return pr, snapshot(repo, number, pr)


def display(text):
    if not isinstance(text, str) or not text.strip():
        raise Error("invalid PR details")
    return "".join(c if c.isprintable() else " " for c in text)


def preview(pr, snap):
    user = pr.get("user")
    author = user.get("login") if isinstance(user, dict) else None
    fork, branch, head = snap.source
    return (
        f"{snap.repo} #{snap.number} (open) {display(pr.get('title'))}\n"
        f"  Author: @{display(author)}\n"
        f"  Target: master {snap.master}\n"
        f"  Source: {display(fork)}:{display(branch)} {head}\n"
        "  Action: close and reopen to trigger l10n.yml"
    )


def scope(snap):
    # Both snapshots already require base.sha to match master.
    return snap.repo, snap.number, snap.workflow, snap.source, snap.master


def process(repo, number, args):
    stage = "preflight"
    try:
        pr, snap = preflight(repo, number)
        if not args.trigger:
            print(preview(pr, snap), end="\n\n", flush=True)
            return 0
        if not args.yes:
            stage = "confirmation"
            try:
                accepted = confirm(
                    preview(pr, snap), f"Close and reopen {repo} #{number}?"
                )
            except OSError:
                raise Error("cannot confirm on terminal") from None
            if not accepted:
                raise Error("cancelled")
            stage = "revalidation"
            _, refreshed = preflight(repo, number)
            if scope(refreshed) != scope(snap):
                raise Error("confirmed target changed")
            snap = refreshed
        stage = "close and reopen"
        reopened = close_and_reopen(repo, number)
        stage = "PR restored, run unconfirmed"
        mode, url = poll(snap, reopened)
        print(f"#{number} master={snap.master} {mode} {url}", flush=True)
        return 0
    except RecoveryError as exc:
        print(exc, file=sys.stderr)
        return exc.exit_code
    except KeyboardInterrupt:
        print(f"{repo} #{number} {stage}: interrupted", file=sys.stderr)
        return 130
    except Exception as exc:
        reason = str(exc) if isinstance(exc, Error) else "unexpected failure"
        print(f"{repo} #{number} {stage}: {reason}", file=sys.stderr)
        return 1


def main():
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
        epilog="Preview requires read access to Pull requests, Actions, and Contents. "
        "Triggering also requires PR write access and leaves events in PR history. "
        "If recovery fails, inspect the PR "
        "and reopen it manually with gh pr reopen NUMBER --repo OWNER/REPO if "
        "closed and unmerged. Verification does not wait for a passing build. "
        "For unattended execution use --trigger --yes.",
    )
    parser.add_argument(
        "--trigger",
        action="store_true",
        help="confirm each PR on /dev/tty before closing and reopening it",
    )
    parser.add_argument(
        "--yes", action="store_true", help="skip confirmation with --trigger"
    )
    parser.add_argument("PR", nargs="+", type=pr_number)
    args = parser.parse_args()
    if args.yes and not args.trigger:
        parser.error("--yes requires --trigger")
    try:
        repo = repository()
        if not args.trigger:
            print(
                "Preview only. Use --trigger to close and reopen each PR.",
                file=sys.stderr,
            )
        for number in dict.fromkeys(args.PR):
            status = process(repo, number, args)
            if status:
                return status
    except Error as exc:
        print(exc, file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        return 130
    return 0


if __name__ == "__main__":
    sys.exit(main())
