"""Snapshot the localization workflow and identify a fresh run."""

import json
import re
import time
from concurrent.futures import ThreadPoolExecutor, as_completed, wait
from dataclasses import dataclass, replace
from datetime import UTC, datetime, timedelta
from email.utils import parsedate_to_datetime
from urllib.parse import urlencode

from .common import Error, TransportError, api

WORKFLOW = "actions/workflows/l10n.yml"
EVENT = "pull_request_target"
RUNS_PATH = WORKFLOW + f"/runs?event={EVENT}&per_page="
RUNS = RUNS_PATH + "100"
LATEST = RUNS_PATH + "1"
INVALID = (TypeError, ValueError, KeyError, AttributeError, OverflowError)


def positive(value):
    if type(value) is not int or value <= 0:
        raise ValueError
    return value


def run_url(repo, run):
    url = f"https://github.com/{repo}/actions/runs/{positive(run['id'])}"
    if run["html_url"].lower() != url.lower():
        raise ValueError
    return url


def validate_history_run(repo, run):
    run_url(repo, run)
    positive(run["run_attempt"])
    for key in ("status", "conclusion"):
        if run.get(key) is not None and not isinstance(run[key], str):
            raise ValueError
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


def pr_tips(pr):
    """Validate the two advertised tips without reading any other endpoint."""
    try:
        return _pr_tips(pr)
    except INVALID:
        raise Error("invalid PR branch or commit data") from None


def _pr_tips(pr):
    master = pr["base"]["sha"]
    head = pr["head"]
    source = (head["repo"]["full_name"], head["ref"], head["sha"])
    if (
        pr["state"] != "open"
        or pr["base"]["ref"] != "master"
        or not all(isinstance(v, str) and v for v in source)
        or not re.fullmatch("[0-9a-f]{40}", master)
        or not re.fullmatch("[0-9a-f]{40}", head["sha"])
    ):
        raise ValueError
    return master, source


def master_ref(repo, timeout=15):
    return api(repo, "git/ref/heads/master", timeout=timeout)


def live_master(repo):
    """The PR's base.sha can lag behind the live branch."""
    ref = master_ref(repo)
    try:
        sha = ref["object"]["sha"]
        if (
            ref.get("ref", "refs/heads/master") != "refs/heads/master"
            or ref["object"].get("type", "commit") != "commit"
            or not re.fullmatch("[0-9a-f]{40}", sha)
        ):
            raise ValueError
        return sha
    except INVALID:
        raise Error("invalid refs/heads/master response") from None


def tips(number, pr, ref):
    master, source = _pr_tips(pr)
    if pr["number"] != number or ref["object"]["sha"] != master:
        raise ValueError
    return master, source


def validate_pr(repo, number, pr):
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


def _utcnow():
    return datetime.now(UTC)


def _history_query(max_age):
    if not max_age:
        return RUNS, None
    try:
        start = (_utcnow() - timedelta(seconds=max_age + 60)).replace(microsecond=0)
    except OverflowError:
        return RUNS, None
    stamp = start.isoformat().replace("+00:00", "Z")
    return RUNS + "&" + urlencode({"created": ">=" + stamp}), start


def _fetch_pr(repo, number):
    return validate_pr(repo, number, api(repo, f"pulls/{number}"))


def read_batch(repo, numbers, *, max_age, shared=None):
    """Prefetch a group of read-only PRs and surface their errors in input order."""
    with ThreadPoolExecutor(max_workers=4) as pool:
        if shared is None:
            endpoint, start = _history_query(max_age)
            workflow = pool.submit(api, repo, WORKFLOW)
            page = pool.submit(api, repo, endpoint, headers=True)
        pulls = {n: pool.submit(_fetch_pr, repo, n) for n in numbers}
    if shared is None:
        pulls[numbers[0]].result()
        shared = _history_page(
            repo,
            numbers[0],
            workflow.result(),
            page.result(),
            start,
            max_age,
            history=True,
            writing=False,
        )
    return shared, pulls


def snapshot(repo, number, *, history=True, max_age=0, writing=True):
    """Only full preflight independently verifies the target ref."""
    if not writing:
        baseline, pulls = read_batch(repo, [number], max_age=max_age)
        pr = pulls[number].result()
        return pr, baseline.for_pr(number, pr)

    endpoint, start = _history_query(max_age) if history else (LATEST, None)
    pool = ThreadPoolExecutor(max_workers=4)
    try:
        pull = pool.submit(_fetch_pr, repo, number)
        workflow = pool.submit(api, repo, WORKFLOW)
        page = pool.submit(api, repo, endpoint, headers=True)
        ref = pool.submit(master_ref, repo)
        for future in as_completed((pull, workflow, page, ref)):
            future.result()
    finally:
        pool.shutdown(wait=True, cancel_futures=True)

    pr = pull.result()
    try:
        tips(number, pr, ref.result())
    except INVALID:
        raise Error(f"{repo} #{number}: invalid baseline snapshot") from None
    baseline = _history_page(
        repo,
        number,
        workflow.result(),
        page.result(),
        start,
        max_age,
        history=history,
        writing=True,
    )
    return pr, baseline.for_pr(number, pr)


def _history_page(
    repo, number, workflow, response, start, max_age, *, history, writing
):
    def parse(response, limit):
        return _repository_snapshot(repo, number, workflow, response, limit)

    snap = parse(response, 100 if history else 1)
    if start is None:
        return snap

    window = timedelta(seconds=max_age)
    covered = snap.since - start >= window
    if covered:
        if snap.runs or not writing:
            return snap
        # A filtered empty list says nothing about the last sequence number.
        snap = parse(api(repo, LATEST, headers=True), 1)
        if not snap.runs:
            return snap

    # Even a row used only for the sequence cutoff must be valid.
    try:
        for run in snap.runs:
            validate_history_run(repo, run)
    except INVALID:
        raise Error(f"{repo} #{number}: invalid run history") from None

    if covered:
        try:
            age = snap.since - datetime.fromisoformat(snap.runs[0]["created_at"])
        except INVALID:
            pass
        else:
            if age > window:
                return replace(snap, runs=[], total=0)

    # Clock skew or a possible new build requires a full first page.
    fallback = parse(api(repo, RUNS, headers=True), 100)
    sequences = {run["id"]: run["run_number"] for run in fallback.runs}
    # Only runs pushed off a truncated page can legitimately disappear.
    oldest = min(sequences.values()) if fallback.total > 100 else 0
    if (
        fallback.since < snap.since
        or fallback.latest < snap.latest
        or any(
            sequences.get(run["id"]) != run["run_number"]
            for run in snap.runs
            if run["id"] in sequences or run["run_number"] >= oldest
        )
    ):
        raise Error(f"{repo} #{number}: conflicting baseline snapshots")
    fallback.ids.update(snap.ids)
    return fallback


@dataclass
class RepositorySnapshot:
    repo: str
    workflow: int
    since: datetime
    ids: set
    latest: int
    runs: list
    total: int

    def for_pr(self, number, pr):
        master, source = pr_tips(pr)
        return Snapshot(**vars(self), number=number, source=source, master=master)


def _repository_snapshot(repo, number, workflow, response, limit):
    try:
        if workflow["state"] != "active":
            raise Error(f"{repo} #{number}: inactive workflow")
        workflow_id = positive(workflow["id"])
        page, headers = response
        since = parsedate_to_datetime(headers["Date"])
        runs = page["workflow_runs"]
        total = page["total_count"]
        if (
            not since.tzinfo
            or type(total) is not int
            or total < 0
            or not isinstance(runs, list)
            or len(runs) > limit
        ):
            raise ValueError
        # Repeated rows cannot fill a missing slot on the first page.
        # JSON distinguishes booleans, integers and floats even in nested links.
        unique = {json.dumps(run, sort_keys=True): run for run in runs}
        runs = list(unique.values())
        if len(runs) != min(limit, total):
            raise ValueError
        for run in runs:
            if (
                positive(run["workflow_id"]) != workflow_id
                or run["event"] != EVENT
                or run["repository"]["full_name"].lower() != repo.lower()
            ):
                raise ValueError
        ids = {positive(run["id"]) for run in runs}
        latest = max((positive(run["run_number"]) for run in runs), default=0)
        return RepositorySnapshot(repo, workflow_id, since, ids, latest, runs, total)
    except INVALID:
        raise Error(f"{repo} #{number}: invalid baseline snapshot") from None


@dataclass
class Snapshot(RepositorySnapshot):
    master: str
    number: int
    source: tuple

    def verify(self, pr, timeout):
        validate_pr(self.repo, self.number, pr)
        try:
            if tips(self.number, pr, master_ref(self.repo, timeout)) == (
                self.master,
                self.source,
            ):
                return
        except INVALID:
            pass
        raise Error(
            f"{self.repo} #{self.number}: cannot confirm baseline, review range changed"
        )

    def _candidate(self, run):
        uid = positive(run["id"])
        if (
            uid in self.ids
            or positive(run["run_number"]) <= self.latest
            or positive(run["run_attempt"]) != 1
            or positive(run["workflow_id"]) != self.workflow
            or run["event"] != EVENT
            or run["repository"]["full_name"].lower() != self.repo.lower()
            or datetime.fromisoformat(run["created_at"]) < self.since
            or (
                run["head_repository"]["full_name"],
                run["head_branch"],
                run["head_sha"],
            )
            != self.source
        ):
            return
        links = run["pull_requests"]
        url = run_url(self.repo, run)
        if not isinstance(links, list):
            raise ValueError
        if not links:
            return "indirect", url
        if all(
            positive(p["number"]) == self.number
            and p["base"]["ref"] == "master"
            and p["base"]["sha"] == self.master
            and p["head"]["sha"] == self.source[2]
            for p in links
        ):
            return "direct", url

    def match(self, runs, *, deadline=None, label=False, clues=None, possible=None):
        """An unresolved candidate prevents a unique match."""
        matches = []
        if possible is None:
            possible = set()
        try:
            candidates = []
            for run in runs:
                candidate = self._candidate(run)
                if not candidate:
                    continue
                candidates.append((run, candidate))
                possible.add(run["id"])
                if clues is not None:
                    clues.add(candidate[1])
            # Register the entire window before a transient jobs error can
            # interrupt this pass. Only positive exclusion removes a run.
            for run, candidate in candidates:
                evidence = job_evidence(self.repo, run, deadline=deadline, label=label)
                if evidence is False:
                    possible.discard(run["id"])
                elif evidence:
                    matches.append(candidate)
        except INVALID:
            raise Error(f"{self.repo} #{self.number}: invalid run data") from None
        if len(matches) > 1:
            raise Error(f"{self.repo} #{self.number}: ambiguous workflow runs")
        return matches[0] if matches and len(possible) == 1 else None


CHECK = "Check localization commits"
CLEANUP = "Remove retest label"
IGNORE = "Ignore unrelated label (check)"


def scheduled(job):
    if job is None:
        return None
    status, conclusion = job.get("status"), job.get("conclusion")
    if status == "completed":
        if conclusion == "skipped":
            return False
        if conclusion in ("success", "failure", "timed_out"):
            return True
    elif (
        status in ("queued", "in_progress", "waiting", "pending", "requested")
        and conclusion is None
    ):
        return True
    return None


def job_evidence(repo, run, *, deadline=None, label=False):
    """True for a scheduled check, False for an exclusion, None if unresolved."""
    path = f"actions/runs/{run['id']}/attempts/{run['run_attempt']}/jobs?per_page=100"
    page = api(repo, path, timeout=_remaining(deadline) if deadline is not None else 15)
    try:
        jobs = page["jobs"]
        if (
            not isinstance(jobs, list)
            or type(page["total_count"]) is not int
            or page["total_count"] != len(jobs)
            or any(
                job.get("run_id", run["id"]) != run["id"]
                or job.get("run_attempt", run["run_attempt"]) != run["run_attempt"]
                for job in jobs
            )
        ):
            return None
        by_name = {job["name"]: job for job in jobs}
        if len(by_name) != len(jobs):
            return None
        if IGNORE in by_name:
            return (
                False
                if CHECK not in by_name and scheduled(by_name[IGNORE]) is False
                else None
            )
        check = scheduled(by_name.get(CHECK))
        if not label:
            if deadline is None and check is False:
                return None
            return check
        cleanup = scheduled(by_name.get(CLEANUP))
        if False in (check, cleanup):
            return False
        return check and cleanup
    except INVALID:
        return None


def _remaining(deadline):
    seconds = deadline - time.monotonic()
    if seconds <= 0:
        raise Error("workflow verification timed out")
    return min(15, seconds)


def _page(snap, deadline, page):
    since = snap.since.isoformat().replace("+00:00", "Z")
    query = urlencode({"created": ">=" + since, "page": page})
    return api(snap.repo, RUNS + "&" + query, timeout=_remaining(deadline))


def _first_page(snap, pr, deadline):
    # Only speculate on page one. Never paginate before accepting the baseline.
    def verify():
        snap.verify(pr, _remaining(deadline))

    pool = ThreadPoolExecutor(max_workers=2)
    try:
        baseline = pool.submit(verify)
        first = pool.submit(_page, snap, deadline, 1)
        baseline.result()
        # Defer page errors to the run-only retry policy in poll.
        wait([first])
    finally:
        pool.shutdown(wait=True, cancel_futures=True)
    _remaining(deadline)
    return first


def _window(snap, deadline, first):
    # GitHub caps filtered run searches at 1,000 results. If the list
    # shifted between pages, retry from scratch rather than guess uniqueness.
    seen = {}
    total = None
    for page in range(1, 11):
        result = (
            first.result()
            if page == 1 and first is not None
            else _page(snap, deadline, page)
        )
        count = result["total_count"]
        runs = result["workflow_runs"]
        if type(count) is not int or count < 0 or not isinstance(runs, list):
            raise ValueError
        if count > 1000:
            raise ValueError
        if total is None:
            total = count
        expected = min(100, count - (page - 1) * 100)
        if count != total or len(runs) != expected:
            return None
        for run in runs:
            seen[positive(run["id"])] = run
        if page * 100 >= total:
            return seen.values() if len(seen) == total else None


def poll(snap, pr=None, *, label=False):
    clues = set()
    try:
        return _poll(snap, pr, label, clues)
    except Error as exc:
        if label or clues:
            links = sorted(clues) or [
                f"https://github.com/{snap.repo}/actions/workflows/l10n.yml"
            ]
            raise Error(f"{exc}. Inspect {' '.join(links)}") from None
        raise


def _poll(snap, pr, label, clues):
    """Call immediately after confirming open. Return verification mode and URL."""
    deadline = time.monotonic() + 60
    verified = False
    possible = set()
    first = None
    while True:
        try:
            if not verified:
                if label:
                    pr = api(
                        snap.repo, f"pulls/{snap.number}", timeout=_remaining(deadline)
                    )
                first = _first_page(snap, pr, deadline)
                verified = True
            runs = _window(snap, deadline, first)
            if runs is not None:
                match = snap.match(
                    runs, deadline=deadline, label=label, clues=clues, possible=possible
                )
                if match:
                    _remaining(deadline)
                    return match
        except INVALID:
            raise Error("invalid or truncated workflow window") from None
        except Error as exc:
            transient = isinstance(exc, TransportError) or (
                exc.status and 500 <= exc.status < 600
            )
            if not (verified or label) or not (
                transient or (label and exc.status == 404)
            ):
                raise
        first = None
        time.sleep(min(3, _remaining(deadline)))
        _remaining(deadline)
