"""Read-only history check output and batch exit codes."""

import re
import sys

from .actions import run_url


def _field(value):
    return value if value and value.isprintable() else "-"


def _commit(link, side):
    part = link.get(side)
    sha = part.get("sha") if isinstance(part, dict) else None
    return sha if isinstance(sha, str) and re.fullmatch("[0-9a-f]{40}", sha) else "-"


def warn_unknown(snap, decision):
    if decision.result == "UNKNOWN":
        print(
            f"warning: {snap.repo} #{snap.number} UNKNOWN: {decision.reason}. "
            "Triggering may duplicate a build.",
            file=sys.stderr,
        )


def report_check(snap, decision):
    run = decision.run
    number = status = conclusion = base = head = url = "-"
    if run is not None:
        url = run_url(snap.repo, run)
        number = run["run_number"]
        status = _field(run.get("status"))
        conclusion = _field(run.get("conclusion"))
        links = run["pull_requests"]
        if links and all(
            p == links[0] and p.get("number") == snap.number for p in links
        ):
            base = _commit(links[0], "base")
            head = _commit(links[0], "head")

    print(
        f"PR: {snap.repo} #{snap.number}\n"
        f"Master: {snap.master}\n"
        f"Head: {snap.source[2]}\n"
        f"Run: {number}\n"
        f"Status: {status}\n"
        f"Conclusion: {conclusion}\n"
        f"Run base: {base}\n"
        f"Run head: {head}\n"
        f"Verification: {decision.verification}\n"
        f"Result: {decision.result}\n"
        f"Reason: {decision.reason}\n"
        f"URL: {url}\n",
        flush=True,
    )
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
