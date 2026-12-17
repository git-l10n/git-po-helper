"""Select historical evidence from the baseline page without further I/O."""

import re
from dataclasses import dataclass

from .actions import EVENT, INVALID, positive, run_url
from .common import Error


@dataclass(frozen=True)
class Selection:
    """A reason blocks verification. No run and no reason means NOT-FOUND."""

    run: dict | None = None
    reason: str | None = None


def _attempts(snap):
    groups = {}
    identities = {}
    for run in snap.runs:
        run_url(snap.repo, run)
        attempt = positive(run["run_attempt"])
        repo = run["repository"]["full_name"]
        event = run["event"]
        workflow = positive(run["workflow_id"])
        if not isinstance(event, str) or not event or not repo:
            raise ValueError
        _validate_source(run)
        identity = repo.lower(), workflow, event
        if identities.setdefault(run["id"], identity) != identity:
            raise ValueError
        attempts = groups.setdefault(run["id"], {})
        attempts.setdefault(attempt, []).append(run)
    for uid, attempts in groups.items():
        if identities[uid] == (snap.repo.lower(), snap.workflow, EVENT):
            yield attempts[max(attempts)]


def _validate_source(run):
    links = run["pull_requests"]
    if not isinstance(links, list):
        raise ValueError
    for link in links:
        if link.get("number") is not None:
            positive(link["number"])
    fork = run["head_repository"]
    if fork is not None and not isinstance(fork["full_name"], str):
        raise ValueError
    branch = run["head_branch"]
    if (branch is not None and not isinstance(branch, str)) or not re.fullmatch(
        "[0-9a-f]{40}", run["head_sha"]
    ):
        raise ValueError


def _related(snap, run):
    links = run["pull_requests"]
    numbers = {p.get("number") for p in links}
    if numbers and snap.number not in numbers and None not in numbers:
        return None

    fork = run["head_repository"]
    name = fork["full_name"].lower() if fork is not None else None
    branch, head = run["head_branch"], run["head_sha"]
    expected, ref, sha = snap.source
    if snap.number not in numbers and name is not None and name != expected.lower():
        return None
    if not links:
        if (name, branch, head) != (expected.lower(), ref, sha):
            return None
        return Selection(run, "no PR association")
    if numbers != {snap.number} or any(p != links[0] for p in links):
        return Selection(run, "ambiguous PR association")
    if name != expected.lower() or branch != ref:
        return Selection(run, "conflicting source")
    return Selection(run)


def select(snap):
    """Resolve reruns before PR ownership, then compare workflow sequence numbers."""
    try:
        candidates = {}
        for rows in _attempts(snap):
            related = [match for row in rows if (match := _related(snap, row))]
            if not related:
                continue
            number = max(row["run_number"] for row in rows)
            if number in candidates:
                candidates[number] = Selection(reason="conflicting run IDs")
            elif len(rows) > 1:
                candidates[number] = Selection(reason="conflicting attempt data")
            else:
                candidates[number] = related[0]
        if candidates:
            return candidates[max(candidates)]
        if snap.total > 100:
            return Selection(reason="truncated history")
        return Selection()
    except INVALID:
        raise Error(f"{snap.repo} #{snap.number}: invalid run history") from None
