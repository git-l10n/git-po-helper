"""Match workflow history to PR sources and share reads across checks."""

from dataclasses import dataclass, replace
from datetime import datetime, timedelta
from itertools import islice

from .actions import (
    EVENT,
    INVALID,
    job_evidence,
    live_master,
    positive,
    read_batch,
    run_url,
    validate_history_run,
)
from .common import AuthenticationError, Error
from .labels import requested_at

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
        repo, workflow, event = identities[uid]
        if (repo, workflow) == (snap.repo.lower(), snap.workflow) and event == EVENT:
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


def select(snap, attempts=None, cache=None):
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
        if cache is None:
            cache = {}
        for number in sorted(candidates, reverse=True):
            candidate = candidates[number]
            if candidate.reason:
                return candidate
            run = candidate.run
            key = run["id"], run["run_attempt"]
            if key not in cache:
                try:
                    cache[key] = job_evidence(snap.repo, run)
                except Error as exc:
                    # A denied jobs read would also prevent verification
                    # after writing. Do not turn it into permission to retry.
                    if isinstance(exc, AuthenticationError) or exc.status in (401, 403):
                        raise
                    cache[key] = None
            if cache[key] is None:
                return Selection(run, "incomplete check job evidence")
            if cache[key]:
                return candidate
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
        and head.get("sha") == run["head_sha"]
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
    linked = bool(run.get("pull_requests"))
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


def _duration(seconds):
    for size, unit in ((86400, "d"), (3600, "h"), (60, "m")):
        if seconds % size == 0:
            return f"{seconds // size}{unit}"
    return f"{seconds}s"


def decide(snap, max_age=DEFAULT_MAX_AGE, *, attempts=None, cache=None):
    """Avoid recent duplicate builds without inferring the event's master SHA."""
    selected = select(snap, attempts, cache)
    run = selected.run
    if selected.reason:
        return Decision("UNKNOWN", selected.reason, run)
    if run is None:
        reason = "no matching workflow in the checked history"
        if max_age:
            reason = f"no matching workflow within {_duration(max_age)}"
        return Decision("NOT-FOUND", reason)
    if not run["pull_requests"]:
        # _related already required an exact fork, branch and commit match.
        return _matched_result(snap, run, max_age)
    link = run["pull_requests"][0]
    if not _consistent(snap, run, link):
        return Decision("UNKNOWN", "incomplete or conflicting PR evidence", run)
    if link["head"]["sha"] != snap.source[2]:
        return Decision("OUTDATED", "linked PR head differs", run, "PR link")
    return _matched_result(snap, run, max_age)


def existing_retest(snap, max_age):
    """Only accept a unique first attempt since the current label was added."""
    added = requested_at(snap.repo, snap.number)
    if added is None or added > snap.since or snap.total > len(snap.runs):
        return None
    window = replace(snap, since=added, ids=set(), latest=0)
    try:
        groups = list(_attempts(snap))
    except INVALID:
        raise Error("invalid retest history") from None
    if any(len(rows) != 1 for rows in groups):
        return None
    runs = [rows[0] for rows in groups]
    match = window.match(runs, label=True)
    if not match:
        return None
    run = next(row for row in runs if run_url(snap.repo, row) == match[1])
    if datetime.fromisoformat(run["created_at"]) > snap.since:
        return None
    if run["pull_requests"] and not _consistent(snap, run, run["pull_requests"][0]):
        return None
    decision = _matched_result(snap, run, max_age)
    return decision if decision.skip else None


class CheckBatch:
    """Keep the validated first page and rerun groups for one --check invocation."""

    def __init__(self, repo, numbers, max_age):
        self.repo = repo
        self.numbers = iter(numbers)
        self.max_age = max_age
        self.shared = None
        self.master = None
        self.attempts = None
        self.pulls = {}
        self.jobs = {}

    def snapshot(self, number):
        if not self.pulls:
            group = list(islice(self.numbers, 4))
            self.shared, self.pulls = read_batch(
                self.repo, group, max_age=self.max_age, shared=self.shared
            )
        pr = self.pulls.pop(number).result()
        snap = self.shared.for_pr(number, pr)
        if self.master is None:
            self.master = live_master(self.repo)
        snap.master = self.master
        return pr, snap

    def decision(self, snap):
        if self.attempts is None:
            try:
                self.attempts = tuple(_attempts(snap))
            except INVALID:
                raise Error(
                    f"{self.repo} #{snap.number}: invalid run history"
                ) from None
        return decide(snap, self.max_age, attempts=self.attempts, cache=self.jobs)
