"""Preview a UTF-8 comment, replacing {{author}} with the PR creator's @login."""

import argparse
import sys
from pathlib import Path

from pr_tools.common import Error, api, pr_number, repository
from pr_tools.duplicates import THRESHOLD, comment_url, compare, recent


def read_template(filename):
    raw = sys.stdin.buffer.read() if filename == "-" else Path(filename).read_bytes()
    body = raw.decode("utf-8")
    if not body.strip():
        raise Error("empty comment")
    return body


def render(repo, number, body):
    pr = api(repo, f"pulls/{number}")
    if not isinstance(pr, dict) or pr.get("number") != number:
        raise Error("invalid pull request")
    if "{{author}}" in body:
        user = pr.get("user")
        login = user.get("login") if isinstance(user, dict) else None
        if not isinstance(login, str) or not login.strip():
            raise Error("missing author")
        body = body.replace("{{author}}", "@" + login)
    return body


def confirm(repo, number, body):
    # stdin may contain the template, and stdout is reserved for the URL.
    try:
        with (
            open("/dev/tty", encoding="utf-8") as reader,
            open("/dev/tty", "w", encoding="utf-8") as writer,
        ):
            print(body, end="" if body.endswith("\n") else "\n", file=writer)
            print(
                f"Post this comment to {repo} #{number}? [y/N] ",
                end="",
                file=writer,
                flush=True,
            )
            answer = reader.readline()
    except OSError:
        raise Error(
            "cannot confirm on terminal. Use --send --yes for unattended posting."
        ) from None
    if answer.strip().lower() not in ("y", "yes"):
        raise Error("cancelled, no comment posted")


def duplicate(repo, number, body, report):
    history = recent(repo, number)
    best = None
    for checked, (url, previous) in enumerate(history.items(), 1):
        result = compare(body, previous)
        if not result.excluded and result.score >= THRESHOLD:
            if report:
                print_check(repo, number, checked, result, url)
            else:
                print(
                    f"{repo} #{number}: warning: skipping duplicate comment "
                    f"({result.score:.2%})\n{url}",
                    file=sys.stderr,
                )
            return True
        if best is None or result.score > best.score:
            best = result
    if report:
        print_check(repo, number, len(history), best)
    return False


def print_check(repo, number, checked, result, url=None):
    verdict = "DUPLICATE" if url else "NO DUPLICATE"
    lines = [f"[{verdict}] {repo} #{number}"]
    fields = [("Comments checked", checked)]
    if result:
        content = (
            f"{result.content:.2%}"
            if result.content is not None
            else "N/A (short text)"
        )
        fields.extend(
            [
                ("Raw similarity", f"{result.raw:.2%}"),
                ("Content similarity", content),
                ("Threshold", f"{THRESHOLD:.2%}"),
            ]
        )
        if result.excluded:
            fields.append(("Excluded", result.excluded))
        if url:
            fields.append(("Existing comment", url))
    else:
        fields.append(("Reason", "No prior comments by this account"))
    lines.extend(f"  {label + ':':<20}{value}" for label, value in fields)
    print("\n".join(lines), file=sys.stderr if url else sys.stdout, flush=True)


def post(repo, number, body):
    reply = api(repo, f"issues/{number}/comments", method="POST", data={"body": body})
    url = reply.get("html_url") if isinstance(reply, dict) else None
    return comment_url(repo, number, url)


def parse_args():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument(
        "--send",
        action="store_true",
        help="skip duplicates by default and ask before posting",
    )
    checks = parser.add_mutually_exclusive_group()
    checks.add_argument(
        "--check",
        action="store_true",
        help="check your last three comments (default with --send)",
    )
    checks.add_argument(
        "--no-check", action="store_true", help="skip the duplicate check with --send"
    )
    parser.add_argument(
        "--yes", action="store_true", help="skip only the confirmation with --send"
    )
    parser.add_argument(
        "-f", "--file", required=True, help="UTF-8 comment template or - for stdin"
    )
    parser.add_argument("PR", type=pr_number, nargs="+", help="pull request number(s)")
    args = parser.parse_intermixed_args()
    if args.no_check and not args.send:
        parser.error("--no-check requires --send")
    if args.yes and not args.send:
        parser.error("--yes requires --send")
    return args


def main():
    args = parse_args()
    numbers = list(dict.fromkeys(args.PR))
    target = "configuration"
    stage = "read template"
    status = 0
    try:
        repo = repository()
        target = repo
        template = read_template(args.file)
        for number in numbers:
            target = f"{repo} #{number}"
            stage = "prepare comment"
            body = render(repo, number, template)
            if not (args.check or args.send):
                if len(numbers) > 1:
                    print(f"--- {target} ---")
                print(body, end="" if body.endswith("\n") else "\n", flush=True)
                continue
            stage = "check duplicates"
            if not args.no_check and duplicate(
                repo, number, body, report=not args.send
            ):
                if not args.send:
                    status = 3
                continue
            if not args.send:
                continue
            if not args.yes:
                stage = "confirm comment"
                confirm(repo, number, body)
            stage = "POST unconfirmed, check the PR before retrying"
            print(post(repo, number, body), flush=True)
        if not (args.check or args.send):
            label = target if len(numbers) == 1 else repo
            print(
                f"{label}: preview only. Use --send [--no-check] to post.",
                file=sys.stderr,
            )
        return status
    except (KeyboardInterrupt, Exception) as exc:
        interrupted = isinstance(exc, KeyboardInterrupt)
        reason = "interrupted" if interrupted else "comment failed"
        if isinstance(exc, Error):
            reason = str(exc)
        elif isinstance(exc, OSError | UnicodeError):
            reason = "I/O or UTF-8 error"
        print(f"{target} {stage}: {reason}", file=sys.stderr)
        return 130 if interrupted else 1


if __name__ == "__main__":
    sys.exit(main())
