"""Configuration and bounded GitHub requests for PR maintenance."""

import argparse
import json
import re
import subprocess
import tomllib
from email.parser import BytesHeaderParser
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parent.parent
CONFIG = SCRIPTS_DIR / "github.toml"
DEFAULT = "git-l10n/git-po"


def pr_number(value):
    if not value.isascii() or not value.isdecimal() or not int(value):
        raise argparse.ArgumentTypeError("expected a positive PR number")
    return int(value)


class Error(Exception):
    """A safe diagnostic. Never include remote messages or request bodies."""

    def __init__(self, message, status=None):
        super().__init__(message)
        self.status = status


class InvalidJSON(Error):
    """The request succeeded but the response body could not be decoded."""


class RequestTimeout(Error):
    """The request exhausted its allotted time."""


class TransportError(Error):
    """gh reported a transient network failure."""


def repository():
    try:
        CONFIG.lstat()  # Only a missing entry permits the default repository.
    except FileNotFoundError:
        return DEFAULT
    except OSError:
        raise Error("cannot inspect github.toml") from None
    try:
        with CONFIG.open("rb") as stream:
            repo = tomllib.load(stream).get("repository", DEFAULT)
    except (OSError, ValueError):
        raise Error("cannot read or parse github.toml") from None
    if (
        not isinstance(repo, str)
        or not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_.-]+", repo)
        or repo.split("/")[1] in (".", "..")
    ):
        raise Error("invalid github.toml repository (expected owner/repo)")
    return repo


def api(
    repo,
    endpoint,
    *,
    method="GET",
    data=None,
    timeout=15,
    headers=False,
    api_version=None,
):
    """Return decoded JSON, optionally paired with HTTP response headers."""
    stage = f"{repo} {method} {endpoint.split('?')[0]}"
    return request(
        f"repos/{repo}/{endpoint}",
        stage,
        method,
        data,
        timeout,
        headers,
        api_version=api_version,
    )


def create_comment(repo, number, body):
    return api(repo, f"issues/{number}/comments", method="POST", data={"body": body})


def graphql(query, variables):
    result = request(
        "graphql",
        "GraphQL query",
        "POST",
        {"query": query, "variables": variables},
        15,
        False,
    )
    if not isinstance(result, dict) or result.get("errors") or not result.get("data"):
        raise Error("incomplete GraphQL response")
    return result["data"]


def request(endpoint, stage, method, data, timeout, headers, *, api_version=None):
    if timeout <= 0:
        raise RequestTimeout(f"{stage}: deadline expired")
    args = [
        "gh",
        "api",
        "--hostname",
        "github.com",
        "--include",
        "--method",
        method,
        endpoint,
    ]
    if api_version is not None:
        args.extend(["-H", f"X-GitHub-Api-Version: {api_version}"])
    body = b""
    if data is not None:
        args.extend(["--input", "-"])
        body = json.dumps(data).encode()
    try:
        result = subprocess.run(
            args, input=body, capture_output=True, timeout=min(15, timeout)
        )
    except subprocess.TimeoutExpired:
        raise RequestTimeout(f"{stage}: timeout") from None
    except OSError:
        raise Error(f"{stage}: cannot execute gh") from None
    return decode(result, stage, headers)


def decode(result, stage, headers):
    head, _, body = result.stdout.replace(b"\r\n", b"\n").partition(b"\n\n")
    line, _, fields = head.partition(b"\n")
    match = re.match(rb"HTTP/\S+ ([0-9]{3})\b", line)
    status = int(match[1]) if match else None
    if result.returncode or not status or not 200 <= status < 300:
        if result.returncode == 4:
            raise Error(f"{stage}: gh authentication required")
        if result.returncode == 2:
            raise Error(f"{stage}: gh cancelled")
        # Exit 1 also covers local errors. Retry only recognizable network
        # failures, without exposing gh diagnostics or retrying timeouts.
        if (
            result.returncode == 1
            and not result.stdout
            and (result.stderr or b"")
            .rstrip()
            .endswith(
                (
                    b": connection reset by peer",
                    b": connection refused",
                    b": temporary failure in name resolution",
                    b": network is unreachable",
                    b": unexpected EOF",
                    b": EOF",
                )
            )
        ):
            raise TransportError(f"{stage}: gh failed")
        reason = f"HTTP {status}" if status else "gh failed"
        raise Error(f"{stage}: {reason}", status)
    try:
        value = json.loads(body)
    except (ValueError, RecursionError):
        raise InvalidJSON(f"{stage}: invalid JSON", status) from None
    if headers:
        return value, BytesHeaderParser().parsebytes(fields)
    return value
