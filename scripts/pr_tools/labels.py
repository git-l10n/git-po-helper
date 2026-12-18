"""Check eligibility and append the retest label at most once."""

from datetime import datetime

from .common import Error, api

LABEL = "l10n-retest"


def eligible(repo, pr):
    default = pr["base"]["repo"].get("default_branch")
    if not (
        repo.lower().endswith("/git-po")
        or "l10n" in pr.get("head", {}).get("ref", "").lower()
        or (isinstance(default, str) and "l10n" in default.lower())
    ):
        raise Error("repository and branches do not match the l10n.yml filters")


def present(labels):
    if not isinstance(labels, list) or any(
        not isinstance(item, dict) or not isinstance(item.get("name"), str)
        for item in labels
    ):
        raise Error("invalid label list")
    return any(item["name"].lower() == LABEL for item in labels)


def requested_at(repo, number):
    """Find the latest unambiguous addition, including later removals."""
    latest = None
    added = False
    for page in range(1, 11):
        events = api(repo, f"issues/{number}/events?per_page=100&page={page}")
        if not isinstance(events, list) or len(events) > 100:
            return None
        for event in events:
            if not isinstance(event, dict) or not isinstance(event.get("event"), str):
                return None
            if event["event"] not in ("labeled", "unlabeled"):
                continue
            if not present([event.get("label")]):
                continue
            try:
                when = datetime.fromisoformat(event["created_at"])
            except (KeyError, TypeError, ValueError):
                return None
            if not when.tzinfo:
                return None
            if latest is None or when > latest:
                latest = when
                added = event["event"] == "labeled"
            elif when == latest:
                added = False
        if len(events) < 100:
            return latest if added else None
    return None


def require_label(repo):
    try:
        label = api(repo, f"labels/{LABEL}")
    except Error as exc:
        if exc.status == 404:
            raise Error(
                f"missing repository label. Create {LABEL} in {repo} first"
            ) from None
        raise
    if not present([label]):
        raise Error("unexpected repository label")


def add(repo, number):
    """Return a warning for uncertain writes. Only read requests may follow."""
    try:
        labels = api(
            repo, f"issues/{number}/labels", method="POST", data={"labels": [LABEL]}
        )
        if not present(labels):
            raise Error(f"response missing {LABEL}")
    except Error as exc:
        if exc.status and 400 <= exc.status < 500 and exc.status != 408:
            raise Error(f"label rejected: {exc}") from None
        return f"label write unconfirmed: {exc}. Check Actions before retrying."
