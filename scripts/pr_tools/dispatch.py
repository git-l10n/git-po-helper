"""Submit exactly one localization dispatch and locate its run by ID."""

import re
import time

from .actions import INVALID, WORKFLOW, positive, run_url
from .common import Error, RequestTimeout, TransportError, api

EVENT = "workflow_dispatch"


def title(number):
    return f"L10n retest PR #{number}"


def url(repo, run_id):
    return f"https://github.com/{repo}/actions/runs/{run_id}"


def dispatch(snap):
    try:
        data = api(
            snap.repo,
            WORKFLOW + "/dispatches",
            method="POST",
            api_version="2026-03-10",
            data={"ref": "master", "inputs": {"pr": str(snap.number)}},
        )
    except Error as exc:
        if exc.status and 400 <= exc.status < 500 and exc.status != 408:
            raise Error(f"dispatch rejected: {exc}") from None
        raise Error(
            f"dispatch unconfirmed, check Actions before retrying: {exc}"
        ) from None

    try:
        run_id = positive(data["workflow_run_id"])
    except INVALID:
        raise Error(
            "dispatch unconfirmed, missing valid run ID. Check Actions before retrying"
        ) from None
    web = url(snap.repo, run_id)
    rest = f"https://api.github.com/repos/{snap.repo}/actions/runs/{run_id}"
    if data.get("html_url") != web or data.get("run_url") != rest:
        raise Error(f"dispatch unconfirmed, unexpected response URLs. Inspect {web}")
    return run_id


def verify_run(snap, run_id):
    """Return the actual base, which may have advanced since preflight."""
    deadline = time.monotonic() + 60
    while (remaining := deadline - time.monotonic()) > 0:
        try:
            run = api(snap.repo, f"actions/runs/{run_id}", timeout=min(15, remaining))
        except Error as exc:
            if exc.status != 404 and not isinstance(
                exc, TransportError | RequestTimeout
            ):
                raise
            time.sleep(max(0, min(2, deadline - time.monotonic())))
            continue
        if time.monotonic() >= deadline:
            break
        try:
            if (
                run_url(snap.repo, run) == url(snap.repo, run_id)
                and run["repository"]["full_name"].lower() == snap.repo.lower()
                and positive(run["workflow_id"]) == snap.workflow
                and run["event"] == EVENT
                and run["display_title"] == title(snap.number)
                and run["head_branch"] == "master"
                and re.fullmatch("[0-9a-f]{40}", run["head_sha"])
            ):
                return run["head_sha"]
        except INVALID:
            pass
        raise Error("run does not match dispatch")
    raise Error("workflow verification timed out")
