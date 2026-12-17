"""Close and reopen open PRs targeting master, then verify new l10n runs."""

import argparse
import sys

from pr_actions import poll, snapshot
from pr_common import Error, api, repository
from pr_restore import RecoveryError, close_and_reopen


def pr_number(value):
    if not value.isascii() or not value.isdecimal() or not int(value):
        raise argparse.ArgumentTypeError("expected a positive PR number")
    return int(value)


def preflight(repo, number):
    pr = api(repo, f"pulls/{number}")
    if (not isinstance(pr, dict) or pr.get("state") != "open"
            or pr.get("merged") is not False or pr.get("merged_at") is not None
            or not isinstance(pr.get("base"), dict) or pr["base"].get("ref") != "master"):
        raise Error("expected an open, unmerged PR targeting master")
    return snapshot(repo, number, pr)


def process(repo, number):
    stage = "preflight"
    try:
        snap = preflight(repo, number)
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
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("PR", nargs="+", type=pr_number)
    numbers = parser.parse_args().PR
    try:
        repo = repository()
        for number in dict.fromkeys(numbers):
            status = process(repo, number)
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
