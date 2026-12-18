"""Terminal reports and machine-readable output for PR triggers."""

import os
import re
import sys

from .actions import run_url
from .common import Error
from .duplicates import comment_url
from .labels import present


def fields(values):
    return "\n".join(f"  {key:<13}: {value}" for key, value in values.items())


def label(name, stream):
    colors = {"SUCCESS": 32, "SKIPPED": 33, "WARNING": 33, "ERROR": 31}
    tag = f"[{name}]"
    if stream.isatty() and "NO_COLOR" not in os.environ and name in colors:
        return f"\033[1;{colors[name]}m{tag}\033[0m"
    return tag


def display(text):
    if not isinstance(text, str) or not text.strip():
        raise Error("invalid PR details")
    return "".join(c if c.isprintable() else " " for c in text)


def preview(pr, repo, number, tips, pretty=False, args=None, *, skip=False):
    action = (
        "close and reopen to trigger l10n.yml"
        if args and args.use_close_reopen
        else "add the l10n-retest label"
    )
    if not args or not args.no_comment:
        if args and args.use_close_reopen:
            action = "post /retest then " + action
        else:
            action += " then post /retest"
    if skip:
        action = "skip and leave l10n-retest unchanged"
    elif not (args and args.use_close_reopen) and present(pr.get("labels")):
        action = "remove existing l10n-retest then " + action
    user = pr.get("user")
    author = user.get("login") if isinstance(user, dict) else None
    base, (fork, branch, head) = tips
    target = display(pr["base"].get("ref") or "-")
    if pretty:
        return fields(
            {
                "PR": f"{repo} #{number} (open)",
                "Title": display(pr.get("title")),
                "Author": f"@{display(author)}",
                "Target": f"{target} (PR base {base[:12]})",
                "Source": f"{display(fork)}:{display(branch)} ({head[:12]})",
                "Action": action,
            }
        )
    return (
        f"{repo} #{number} (open) {display(pr.get('title'))}\n"
        f"  Author: @{display(author)}\n"
        f"  Target: {target} (PR base {base})\n"
        f"  Source: {display(fork)}:{display(branch)} {head}\n"
        f"  Action: {action}"
    )


def comment_note(repo, number, reply):
    if reply is None:
        return ""
    try:
        link = comment_url(
            repo, number, reply.get("html_url") if isinstance(reply, dict) else None
        )
    except Error:
        link = f"https://github.com/{repo}/pull/{number}"
    return f" (/retest posted: {link})"


class TriggerReport:
    def __init__(self, args):
        self.max_age = args.max_age
        self.quiet = args.quiet
        self.pretty = sys.stdout.isatty() and not args.quiet
        self.progress = self.pretty and sys.stderr.isatty()
        self.pending = False
        self.triggered = self.skipped = 0

    def begin(self, repo, number, args):
        if self.progress:
            print(f"\nTriggering checks for {repo} #{number}", file=sys.stderr)
            print(
                fields(
                    {
                        "History check": "Skipped (--no-check)"
                        if args.no_check
                        else "Enabled",
                        "Confirmation": "Skipped (--yes)" if args.yes else "Required",
                        "Trigger": "close/reopen"
                        if args.use_close_reopen
                        else "l10n-retest label",
                        "Comment": "Skipped (--no-comment)"
                        if args.no_comment
                        else "/retest",
                    }
                ),
                file=sys.stderr,
                flush=True,
            )
        if args.yes:
            self.start(
                "[1/4] Checking PR state"
                if args.use_close_reopen
                else "[1/3] Checking PR state"
            )

    def start(self, message):
        if self.progress:
            print(f"{message + '...':<40}", end="", file=sys.stderr, flush=True)
            self.pending = True

    def finish(self, result="OK"):
        if self.pending:
            self.pending = False
            print(result, file=sys.stderr, flush=True)

    def reopening(self, number, retry, uncertain):
        self.finish("FAILED" if retry else "UNCERTAIN" if uncertain else "OK")
        self.start(
            f"      Retrying ({retry}/3)" if retry else f"[3/4] Reopening PR #{number}"
        )

    def success(self, snap, mode, url, *, partial=False):
        base = snap.pr_base
        if mode == "indirect":
            print(
                f"{snap.repo} #{snap.number}: indirect source match, event base unverified",
                file=sys.stderr,
            )
        self.finish()
        if self.quiet:
            print(url, flush=True)
        elif self.pretty:
            message = "Workflow run located (CI result unchecked)"
            status = "WARNING" if partial else "SUCCESS"
            print(f"\n{label(status, sys.stdout)} {message}\n")
            print(
                fields(
                    {
                        "PR": f"{snap.repo} #{snap.number}",
                        "PR state": "OPEN",
                        "Workflow": "l10n.yml",
                        "Target": display(snap.target_ref or "-"),
                        "PR base": base[:12],
                        "Head": snap.source[2][:12],
                        "Verification": mode.upper(),
                        "URL": url,
                    }
                ),
                flush=True,
            )
        else:
            print(
                f"#{snap.number} {display(snap.target_ref or 'base')}={base} {mode} {url}",
                flush=True,
            )
        if not partial:
            self.triggered += 1

    def skip(self, snap, decision, *, recheck=False):
        warn_unknown(snap, decision)
        if not decision.skip:
            if self.progress and not recheck and decision.result != "UNKNOWN":
                if decision.run is None:
                    print(
                        f"\n[TRIGGER] {decision.reason.capitalize()}",
                        file=sys.stderr,
                    )
                else:
                    print(
                        "\n[RETRIGGER] Previous workflow does not prevent a new run",
                        file=sys.stderr,
                    )
                    print(history_fields(snap, decision), file=sys.stderr)
            return False
        if self.quiet:
            self.skipped += 1
            return True
        if self.pretty and sys.stderr.isatty():
            title = (
                "Recent workflow already exists"
                if self.max_age
                else "Matching workflow already exists"
            )
            if decision.result == "FAILED":
                title = "Workflow already ran and reported failure"
            print(f"\n{label('SKIPPED', sys.stderr)} {title}", file=sys.stderr)
            print(history_fields(snap, decision), file=sys.stderr)
            print("Use --trigger --no-check to force a new build.", file=sys.stderr)
        else:
            print(
                f"{snap.repo} #{snap.number} skipped: {decision.reason} "
                f"[{decision.verification}] {run_url(snap.repo, decision.run)}",
                file=sys.stderr,
            )
        self.skipped += 1
        return True

    def declined(self, repo, number):
        self.skipped += 1
        if not self.quiet:
            print(
                f"{label('SKIPPED', sys.stderr)} {repo} #{number} declined",
                file=sys.stderr,
            )

    def error(self, message):
        self.finish("FAILED")
        print(label("ERROR", sys.stderr), message, file=sys.stderr)

    def summary(self, total, code):
        if total > 1 and self.progress:
            failed = int(code != 0)
            print("\nSummary", file=sys.stderr)
            print(
                fields(
                    {
                        "Total": total,
                        "Triggered": self.triggered,
                        "Skipped": self.skipped,
                        "Failed": failed,
                        "Not attempted": total - self.triggered - self.skipped - failed,
                    }
                ),
                file=sys.stderr,
            )


def _field(value):
    return value if value and value.isprintable() else "-"


def _commit(link, side):
    part = link.get(side)
    sha = part.get("sha") if isinstance(part, dict) else None
    return sha if isinstance(sha, str) and re.fullmatch("[0-9a-f]{40}", sha) else "-"


def warn_unknown(snap, decision):
    if decision.result == "UNKNOWN":
        tag = label("WARNING", sys.stderr) if sys.stderr.isatty() else "warning:"
        print(
            f"{tag} {snap.repo} #{snap.number} UNKNOWN: {decision.reason}. "
            "Triggering may duplicate a build.",
            file=sys.stderr,
        )


def history_fields(snap, decision, pretty=True):
    run = decision.run
    number = status = conclusion = base = head = url = "-"
    if run is not None:
        url = run_url(snap.repo, run)
        number = run["run_number"]
        status = _field(run.get("status"))
        conclusion = _field(run.get("conclusion"))
        links = run.get("pull_requests")
        if links and all(
            p == links[0] and p.get("number") == snap.number for p in links
        ):
            base = _commit(links[0], "base")
            head = _commit(links[0], "head")

    values = {
        "PR": f"{snap.repo} #{snap.number}",
        "Target": display(snap.target_ref or "-"),
        "PR base": snap.pr_base,
        "Head": snap.source[2],
        "Run": number,
        "Status": status,
        "Conclusion": conclusion,
        "Run base": base,
        "Run head": head,
        "Verification": decision.verification,
        "Result": decision.result,
        "Reason": decision.reason,
        "URL": url,
    }
    if not pretty:
        return "\n".join(f"{key}: {value}" for key, value in values.items())
    for key in ("PR base", "Head", "Run base", "Run head"):
        values[key] = values[key][:12]
    if run:
        values["Run"] = f"l10n.yml #{number}"
    return fields(values)


def report_check(snap, decision):
    pretty = sys.stdout.isatty()
    if pretty:
        print(f"[{decision.result}] {'Skip' if decision.skip else 'Trigger allowed'}")
    print(f"Snapshot: {snap.since.isoformat()}")
    print(history_fields(snap, decision, pretty), end="\n\n", flush=True)
    warn_unknown(snap, decision)
    return 3 if decision.skip else 0


def check_status(statuses):
    """Consume PR statuses lazily so a failure stops subsequent checks."""
    result = 3
    for status in statuses:
        if status not in (0, 3):
            return status
        if status == 0:
            result = 0
    return result
