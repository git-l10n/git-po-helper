"""Snapshot the localization workflow and identify a fresh run."""

import json
import re
import time
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from datetime import datetime
from email.utils import parsedate_to_datetime
from urllib.parse import urlencode

from .common import Error, api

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


def tips(number, pr, ref):
    master, source = _pr_tips(pr)
    if pr["number"] != number or ref["object"]["sha"] != master:
        raise ValueError
    return master, source


def snapshot(repo, number, pr):
    workflow = api(repo, WORKFLOW)
    if not isinstance(workflow, dict) or workflow.get("state") != "active":
        raise Error(f"{repo} #{number}: inactive workflow")
    page = api(repo, RUNS, headers=True)
    return _snapshot(repo, number, pr, workflow, page, master_ref(repo), 100)


def trigger_baseline(repo, number, read_pr):
    """Read only the latest run for freshness, never for history decisions."""
    with ThreadPoolExecutor(max_workers=4) as pool:
        pr = pool.submit(read_pr, repo, number)
        workflow = pool.submit(api, repo, WORKFLOW)
        latest = pool.submit(api, repo, LATEST, headers=True)
        master = pool.submit(master_ref, repo)
        return _snapshot(
            repo,
            number,
            pr.result(),
            workflow.result(),
            latest.result(),
            master.result(),
            1,
        )


def _snapshot(repo, number, pr, workflow, response, ref, limit):
    try:
        if workflow["state"] != "active":
            raise Error(f"{repo} #{number}: inactive workflow")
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
        ids = {positive(run["id"]) for run in runs}
        latest = max((positive(run["run_number"]) for run in runs), default=0)
        unique = {json.dumps(run, sort_keys=True): run for run in runs}
        runs = list(unique.values())
        if len(runs) != min(limit, total):
            raise ValueError
        if limit == 1 and runs:
            latest_run = runs[0]
            if (
                positive(latest_run["workflow_id"]) != workflow["id"]
                or latest_run["event"] != EVENT
                or latest_run["repository"]["full_name"].lower() != repo.lower()
            ):
                raise ValueError
        return Snapshot(
            repo,
            number,
            positive(workflow["id"]),
            since,
            ids,
            latest,
            *tips(number, pr, ref),
            runs,
            total,
        )
    except INVALID:
        raise Error(f"{repo} #{number}: invalid baseline snapshot") from None


@dataclass
class Snapshot:
    repo: str
    number: int
    workflow: int
    since: datetime
    ids: set
    latest: int
    master: str
    source: tuple
    runs: list
    total: int

    def verify(self, pr, timeout):
        try:
            if tips(self.number, pr, master_ref(self.repo, timeout)) == (
                self.master,
                self.source,
            ):
                return
        except INVALID:
            pass
        raise Error(f"{self.repo} #{self.number}: cannot confirm baseline")

    def _candidate(self, run):
        uid = positive(run["id"])
        if (
            uid in self.ids
            or positive(run["run_number"]) <= self.latest
            or positive(run["run_attempt"]) != 1
            or run["workflow_id"] != self.workflow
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
        if any(
            p["number"] == self.number
            and p["base"]["ref"] == "master"
            and p["base"]["sha"] == self.master
            and p["head"]["sha"] == self.source[2]
            for p in links
        ):
            return "direct", url

    def match(self, runs):
        """Accept a complete, deduplicated window of workflow runs."""
        try:
            matches = list(filter(None, map(self._candidate, runs)))
        except INVALID:
            raise Error(f"{self.repo} #{self.number}: invalid run data") from None
        if len(matches) > 1:
            raise Error(f"{self.repo} #{self.number}: ambiguous workflow runs")
        return matches[0] if matches else None


def _remaining(deadline):
    seconds = deadline - time.monotonic()
    if seconds <= 0:
        raise Error("workflow verification timed out")
    return min(15, seconds)


def _window(snap, deadline):
    # GitHub caps filtered run searches at 1,000 results. If the list
    # shifted between pages, retry from scratch rather than guess uniqueness.
    since = snap.since.isoformat().replace("+00:00", "Z")
    seen = {}
    total = None
    for page in range(1, 11):
        query = urlencode({"created": ">=" + since, "page": page})
        result = api(snap.repo, RUNS + "&" + query, timeout=_remaining(deadline))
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


def poll(snap, reopened):
    """Call immediately after confirming open. Return verification mode and URL."""
    deadline = time.monotonic() + 60
    snap.verify(reopened, _remaining(deadline))
    while True:
        try:
            runs = _window(snap, deadline)
        except INVALID:
            raise Error("invalid or truncated workflow window") from None
        except Error as exc:
            if exc.status is not None and not 500 <= exc.status < 600:
                raise
        else:
            match = snap.match(runs) if runs is not None else None
            if match:
                _remaining(deadline)
                return match
        time.sleep(min(3, _remaining(deadline)))
        _remaining(deadline)
