"""Check eligibility and append the retest label at most once."""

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


def remove(repo, number):
    """Remove only the retest label. The caller rechecks the PR before adding."""
    try:
        remaining = api(repo, f"issues/{number}/labels/{LABEL}", method="DELETE")
    except Error as exc:
        if exc.status == 404:
            # Actions may have removed it since preflight.
            return
        raise
    if present(remaining):
        raise Error("l10n-retest still present after removal. Check Actions")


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
