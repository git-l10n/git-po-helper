"""Preview a UTF-8 comment, replacing {{author}} with the PR creator's @login."""

import argparse
import re
import sys
from pathlib import Path

from pr_common import Error, api, pr_number, repository


def render(repo, number, filename):
    raw = sys.stdin.buffer.read() if filename == "-" else Path(filename).read_bytes()
    body = raw.decode("utf-8")
    if not body.strip():
        raise Error("empty comment")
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
        with (open("/dev/tty", "r", encoding="utf-8") as reader,
              open("/dev/tty", "w", encoding="utf-8") as writer):
            print(body, end="" if body.endswith("\n") else "\n", file=writer)
            print(f"Post this comment to {repo} #{number}? [y/N] ",
                  end="", file=writer, flush=True)
            answer = reader.readline()
    except OSError:
        raise Error("cannot confirm on terminal. Use --send --yes for unattended posting.") from None
    if answer.strip().lower() not in ("y", "yes"):
        raise Error("cancelled, no comment posted")


def post(repo, number, body):
    reply = api(repo, f"issues/{number}/comments", method="POST", data={"body": body})
    url = reply.get("html_url") if isinstance(reply, dict) else None
    prefix = re.escape(f"https://github.com/{repo}/pull/{number}#issuecomment-")
    if not isinstance(url, str) or not re.fullmatch(prefix + "[0-9]+", url, re.I | re.A):
        raise Error("invalid comment URL")
    return url


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--send", action="store_true",
                        help="show the comment and ask before posting")
    parser.add_argument("--yes", action="store_true",
                        help="skip confirmation with --send")
    parser.add_argument("PR", type=pr_number)
    parser.add_argument("FILE", help="comment template or - for stdin")
    args = parser.parse_args()
    if args.yes and not args.send:
        parser.error("--yes requires --send")
    repo = "configuration"
    stage = "prepare comment"
    try:
        repo = repository()
        body = render(repo, args.PR, args.FILE)
        if not args.send:
            print(f"{repo} #{args.PR}: preview only. Add --send to post.",
                  file=sys.stderr)
            print(body, end="" if body.endswith("\n") else "\n")
            return 0
        if not args.yes:
            stage = "confirm comment"
            confirm(repo, args.PR, body)
        stage = "POST unconfirmed, check the PR before retrying"
        print(post(repo, args.PR, body))
        return 0
    except (KeyboardInterrupt, Exception) as exc:
        interrupted = isinstance(exc, KeyboardInterrupt)
        reason = "interrupted" if interrupted else "comment failed"
        if isinstance(exc, Error):
            reason = str(exc)
        elif isinstance(exc, (OSError, UnicodeError)):
            reason = "I/O or UTF-8 error"
        print(f"{repo} #{args.PR} {stage}: {reason}", file=sys.stderr)
        return 130 if interrupted else 1


if __name__ == "__main__":
    sys.exit(main())
