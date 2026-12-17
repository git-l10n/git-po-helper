"""Snapshot the localization workflow and identify a fresh run."""

import re
from dataclasses import dataclass
from datetime import datetime
from email.utils import parsedate_to_datetime

from pr_common import Error, api

WORKFLOW = "actions/workflows/l10n.yml"
RUNS = WORKFLOW + "/runs?event=pull_request_target&per_page=100"
INVALID = (TypeError, ValueError, KeyError, AttributeError, OverflowError)


def positive(value):
    if type(value) is not int or value <= 0:
        raise ValueError
    return value


def tips(repo, number, pr, timeout):
    master = api(repo, "git/ref/heads/master", timeout=timeout)["object"]["sha"]
    head = pr["head"]
    source = (head["repo"]["full_name"], head["ref"], head["sha"])
    if (pr["number"] != number or pr["state"] != "open"
            or pr["base"]["ref"] != "master" or pr["base"]["sha"] != master
            or not all(isinstance(v, str) and v for v in source)
            or not re.fullmatch("[0-9a-f]{40}", master)
            or not re.fullmatch("[0-9a-f]{40}", head["sha"])):
        raise ValueError
    return master, source


def snapshot(repo, number, pr):
    try:
        workflow = api(repo, WORKFLOW)
        if workflow["state"] != "active":
            raise Error(f"{repo} #{number}: inactive workflow")
        page, headers = api(repo, RUNS, headers=True)
        since = parsedate_to_datetime(headers["Date"])
        runs = page["workflow_runs"]
        if (not since.tzinfo or not isinstance(runs, list)
                or len(runs) != min(100, page["total_count"])):
            raise ValueError
        ids = {positive(run["id"]) for run in runs}
        latest = max((positive(run["run_number"]) for run in runs), default=0)
        return Snapshot(repo, number, positive(workflow["id"]), since, ids,
                        latest, *tips(repo, number, pr, 15))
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

    def verify(self, pr, timeout):
        try:
            if tips(self.repo, self.number, pr, timeout) == (self.master, self.source):
                return
        except INVALID:
            pass
        raise Error(f"{self.repo} #{self.number}: cannot confirm baseline")

    def _candidate(self, run):
        uid = positive(run["id"])
        if (uid in self.ids or positive(run["run_number"]) <= self.latest
                or positive(run["run_attempt"]) != 1
                or run["workflow_id"] != self.workflow
                or run["event"] != "pull_request_target"
                or run["repository"]["full_name"].lower() != self.repo.lower()
                or datetime.fromisoformat(run["created_at"]) < self.since
                or (run["head_repository"]["full_name"], run["head_branch"],
                    run["head_sha"]) != self.source):
            return
        links = run["pull_requests"]
        url = f"https://github.com/{self.repo}/actions/runs/{uid}"
        if not isinstance(links, list) or run["html_url"].lower() != url.lower():
            raise ValueError
        if not links:
            return "indirect", url
        if any(p["number"] == self.number and p["base"]["ref"] == "master"
               and p["base"]["sha"] == self.master and p["head"]["sha"] == self.source[2]
               for p in links):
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
