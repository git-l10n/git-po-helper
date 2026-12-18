"""Submit exactly one localization dispatch and locate its run by ID."""

import re
import time

from .actions import INVALID, WORKFLOW, positive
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


def _pending_fields(snap, run_id, run):
    """Allow incomplete metadata, but reject conflicting identities immediately."""
    if not isinstance(run, dict):
        raise Error("invalid workflow run response")
    repo = run.get("repository")
    if repo is not None and not isinstance(repo, dict):
        raise Error("invalid run repository")
    expected = {
        "id": run_id,
        "html_url": url(snap.repo, run_id),
        "repository.full_name": snap.repo,
        "workflow_id": snap.workflow,
        "event": EVENT,
        "head_branch": "master",
        "head_sha": None,
        "display_title": title(snap.number),
    }
    pending = []
    for key, wanted in expected.items():
        value = (
            (repo or {}).get("full_name")
            if key == "repository.full_name"
            else run.get(key)
        )
        if value is None or value == "":
            pending.append(key)
            continue
        if key == "head_sha":
            matches = isinstance(value, str) and re.fullmatch("[0-9a-f]{40}", value)
        elif key in ("repository.full_name", "html_url"):
            matches = isinstance(value, str) and value.lower() == wanted.lower()
        elif (
            key == "display_title"
            and isinstance(value, str)
            and not re.fullmatch(r"L10n retest PR #[0-9]+", value)
        ):
            # A newly created run may still have a generic title.
            pending.append(key)
            continue
        else:
            matches = type(value) is type(wanted) and value == wanted
        if not matches:
            raise Error(f"run does not match dispatch: {key}")
    return pending


def verify_run(snap, run_id):
    """Return the actual base, which may have advanced since preflight."""
    deadline = time.monotonic() + 60
    pending = []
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
        pending = _pending_fields(snap, run_id, run)
        if not pending:
            return run["head_sha"]
        time.sleep(max(0, min(2, deadline - time.monotonic())))
    detail = f": unconfirmed fields {', '.join(pending)}" if pending else ""
    raise Error(f"workflow verification timed out{detail}")
