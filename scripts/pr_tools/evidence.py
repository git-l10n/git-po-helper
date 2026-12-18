"""Verify the commits actually checked by a completed manual attempt."""

import io
import re
import subprocess
import tempfile
import zipfile
import zlib

from .actions import INVALID, positive, run_url
from .common import Error, api

LIMIT = 8 * 1024 * 1024


def download(repo, artifact_id):
    path = f"repos/{repo}/actions/artifacts/{artifact_id}/zip"
    with tempfile.TemporaryFile() as output:
        subprocess.run(
            ["gh", "api", "--hostname", "github.com", path],
            stdout=output,
            stderr=subprocess.DEVNULL,
            stdin=subprocess.DEVNULL,
            check=True,
            timeout=15,
        )
        if output.tell() > LIMIT:
            raise ValueError
        output.seek(0)
        return output.read(LIMIT)


def report(repo, run):
    uid, attempt = run["id"], run["run_attempt"]
    name = f"l10n-report-{uid}-{attempt}"
    page = api(repo, f"actions/runs/{uid}/artifacts?name={name}")
    (artifact,) = page["artifacts"]
    if (
        positive(page["total_count"]) != 1
        or artifact["name"] != name
        or artifact["expired"] is not False
        or positive(artifact["size_in_bytes"]) > LIMIT
    ):
        raise ValueError
    data = download(repo, positive(artifact["id"]))
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        (entry,) = archive.infolist()
        if (
            entry.filename != "l10n-comment.md"
            or entry.file_size > LIMIT
            or entry.compress_type not in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED)
        ):
            raise ValueError
        header = archive.read(entry).split(b"\n", 3)[2].decode()
    link = f"[Workflow #{run['run_number']} · Attempt {attempt}]({run_url(repo,run)}/attempts/{attempt})"
    match = re.fullmatch(
        r"Commit `([0-9a-f]{12})` · Base `([0-9a-f]{12})` · " + re.escape(link), header
    )
    if not match:
        raise ValueError
    return match.groups()


def checked(snap, run):
    """Return True for verified tips, False for stale tips and None if unknown."""
    repo = snap.repo
    path = f"actions/runs/{run['id']}/attempts/{run['run_attempt']}/jobs?per_page=100"
    try:
        page = api(repo, path)
        if positive(page["total_count"]) != len(page["jobs"]):
            return None
        (job,) = [j for j in page["jobs"] if j["name"] == "Check localization commits"]
        (clone,) = [s for s in job["steps"] if s["name"] == "Run partial clone"]
        (check,) = [s for s in job["steps"] if s["name"] == "Run git-po-helper"]
        if (
            clone["conclusion"] != "success"
            or check["conclusion"] not in ("success", "failure")
            or check["status"] != "completed"
            or check["conclusion"] != run["conclusion"]
        ):
            return None
        prefixes = report(repo, run)
        for prefix, expected in zip(
            prefixes, (snap.source[2], snap.master), strict=True
        ):
            if not expected.startswith(prefix):
                return False
            if api(repo, f"commits/{prefix}")["sha"] != expected:
                return None
        return True
    except (
        Error,
        *INVALID,
        IndexError,
        OSError,
        subprocess.SubprocessError,
        zipfile.BadZipFile,
        zlib.error,
        RuntimeError,
        EOFError,
    ):
        return None
