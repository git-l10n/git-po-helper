"""Select historical evidence from the baseline page without further I/O."""

import re
from dataclasses import dataclass
from datetime import datetime, timedelta

from .actions import EVENT, INVALID, check_snapshot, positive, validate_history_run
from .common import Error

DEFAULT_MAX_AGE = 600  # seconds


@dataclass(frozen=True)
class Selection:
    """A reason blocks verification. No run and no reason means NOT-FOUND."""

    run: dict | None = None
    reason: str | None = None


def _attempts(snap):
    groups = {}
    identities = {}
    for run in snap.runs:
        validate_history_run(snap.repo, run)
        attempt = run["run_attempt"]
        repo = run["repository"]["full_name"]
        event = run["event"]
        workflow = positive(run["workflow_id"])
        if not isinstance(event, str) or not event or not repo:
            raise ValueError
        identity = repo.lower(), workflow, event
        if identities.setdefault(run["id"], identity) != identity:
            raise ValueError
        attempts = groups.setdefault(run["id"], {})
        attempts.setdefault(attempt, []).append(run)
    for uid, attempts in groups.items():
        if identities[uid] == (snap.repo.lower(), snap.workflow, EVENT):
            yield attempts[max(attempts)]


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
        return Selection(run)
    if numbers != {snap.number} or any(p != links[0] for p in links):
        return Selection(run, "ambiguous PR association")
    if name != expected.lower() or branch != ref:
        return Selection(run, "conflicting source")
    return Selection(run)


def select(snap, attempts=None):
    """Resolve reruns before PR ownership, then compare workflow sequence numbers."""
    try:
        candidates = {}
        if attempts is None:
            attempts = _attempts(snap)
        for rows in attempts:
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


@dataclass(frozen=True)
class Decision:
    result: str
    reason: str
    run: dict | None = None
    verification: str = "unknown"

    @property
    def skip(self):
        return self.result in {"SUCCESS", "RECENT", "FAILED", "IN-PROGRESS", "QUEUED"}


def _consistent(snap, run, link):
    base, head = link.get("base"), link.get("head")
    if not isinstance(base, dict) or not isinstance(head, dict):
        return False
    for side, repo in ((base, snap.repo), (head, snap.source[0])):
        sha = side.get("sha")
        if not isinstance(sha, str) or not re.fullmatch("[0-9a-f]{40}", sha):
            return False
        if "repo" in side:
            linked = side["repo"]
            if not isinstance(linked, dict):
                return False
            name = linked.get("full_name")
            if name is not None and (
                not isinstance(name, str) or name.lower() != repo.lower()
            ):
                return False
    return (
        base.get("ref") == "master"
        and head.get("ref", run["head_branch"]) == run["head_branch"]
        and head["sha"] == run["head_sha"]
    )


def _current_result(status, conclusion):
    if status == "completed":
        if conclusion == "success":
            return "SUCCESS", "build succeeded"
        if conclusion == "failure":
            return "FAILED", "build ran and reported failure"
        if conclusion == "timed_out":
            return "TIMED-OUT", "build timed out"
        if conclusion == "cancelled":
            return "CANCELLED", "build was cancelled"
    elif conclusion is None:
        if status == "in_progress":
            return "IN-PROGRESS", "build is running"
        if status in ("queued", "waiting", "requested", "pending"):
            return "QUEUED", "build is queued"
    return "UNKNOWN", "unrecognized run state"


def _matched_result(snap, run, max_age):
    linked = bool(run["pull_requests"])
    result, reason = _current_result(run.get("status"), run.get("conclusion"))
    if not max_age:
        match = "PR link" if linked else "source (base unverified)"
        return Decision(result, f"{reason} (no age limit)", run, match)

    match = "PR link + time" if linked else "source + time (base unverified)"
    # Use GitHub's clock. Updates and reruns must not renew the creation window.
    try:
        age = snap.since - datetime.fromisoformat(run["created_at"])
    except INVALID:
        return Decision("UNKNOWN", "invalid or missing run creation time", run)
    if age < timedelta(0):
        return Decision("UNKNOWN", "run creation time is in the future", run)

    # Compare in integer microseconds even when max_age exceeds timedelta's range.
    seconds = age.days * 86400 + age.seconds
    minutes, remainder = divmod(seconds, 60)
    fraction = f".{age.microseconds:06d}" if age.microseconds else ""
    age_text = f"{minutes}m {remainder:02d}{fraction}s ago"
    if (seconds, age.microseconds) > (max_age, 0):
        window = "10-minute" if max_age == DEFAULT_MAX_AGE else f"{max_age}-second"
        return Decision(
            "EXPIRED", f"created {age_text}, outside the {window} window", run, match
        )
    if result == "SUCCESS":
        result = "RECENT"
    if result != "UNKNOWN":
        reason = "recent " + reason
    limit = "10 minutes" if max_age == DEFAULT_MAX_AGE else f"{max_age} seconds"
    return Decision(
        result, f"{reason} (created {age_text}, within {limit})", run, match
    )


def decide(snap, max_age=DEFAULT_MAX_AGE, *, attempts=None):
    """Avoid recent duplicate builds without inferring the event's master SHA."""
    selected = select(snap, attempts)
    run = selected.run
    if selected.reason:
        return Decision("UNKNOWN", selected.reason, run)
    if run is None:
        return Decision("NOT-FOUND", "no related run")
    if not run["pull_requests"]:
        # _related already required an exact fork, branch and commit match.
        return _matched_result(snap, run, max_age)
    link = run["pull_requests"][0]
    if not _consistent(snap, run, link):
        return Decision("UNKNOWN", "incomplete or conflicting PR evidence", run)
    if (link["base"]["sha"], link["head"]["sha"]) != (snap.master, snap.source[2]):
        return Decision("OUTDATED", "linked master or PR head differs", run, "PR link")
    return _matched_result(snap, run, max_age)


class CheckBatch:
    """Keep the validated first page and rerun groups for one --check invocation."""

    def __init__(self, repo):
        self.repo = repo
        self.snapshot = None
        self.attempts = None

    def check(self, number, max_age):
        snap = check_snapshot(self.repo, number, self.snapshot)
        attempts = self.attempts
        if self.snapshot is None or snap.runs is not self.snapshot.runs:
            try:
                attempts = tuple(_attempts(snap))
            except INVALID:
                raise Error(f"{self.repo} #{number}: invalid run history") from None
        decision = decide(snap, max_age, attempts=attempts)
        self.snapshot, self.attempts = snap, attempts
        return snap, decision
