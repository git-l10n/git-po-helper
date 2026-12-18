import io
import unittest
import zipfile
from unittest.mock import patch

from pr_tools import evidence
from pr_tools.common import Error
from pr_tools.runs import decide

from . import test_runs as fixtures
from .test_runs import HEAD, MASTER, run


def archive(head=HEAD, attempt=2):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w") as out:
        out.writestr(
            "l10n-comment.md",
            f"**result**\n\nCommit `{head[:12]}` · Base `{MASTER[:12]}` · [Workflow #1 · Attempt {attempt}](https://github.com/a/x/actions/runs/1/attempts/{attempt})\n",
        )
    return buf.getvalue()


class EvidenceTest(unittest.TestCase):
    def test_completed_dispatch(self):
        snap = fixtures.HistoryTest().check_page([], evaluate=lambda s: s)
        row = run(
            1,
            event="workflow_dispatch",
            display_title="L10n retest PR #3",
            head_branch="master",
            head_sha=MASTER,
            run_attempt=2,
        )
        snap.manual.runs = [row]
        clone = dict(name="Run partial clone", conclusion="success")
        check = dict(name="Run git-po-helper", status="completed", conclusion="success")
        jobs = dict(
            total_count=1,
            jobs=[dict(name="Check localization commits", steps=[clone, check])],
        )
        item = dict(id=7, name="l10n-report-1-2", expired=False, size_in_bytes=256)
        artifacts = dict(total_count=1, artifacts=[item])

        def result(data=None, error=None):
            if data is None:
                data = archive()
            with (
                patch.object(
                    evidence,
                    "api",
                    side_effect=[
                        error or jobs,
                        artifacts,
                        {"sha": HEAD},
                        {"sha": MASTER},
                    ],
                ) as api,
                patch.object(evidence, "download", return_value=data),
            ):
                decision = decide(snap)
                self.assertEqual(
                    api.call_args_list[0].args[1],
                    "actions/runs/1/attempts/2/jobs?per_page=100",
                )
                return decision.result

        self.assertEqual(result(), "RECENT")
        self.assertEqual(result(archive("c" * 40)), "OUTDATED")
        self.assertEqual(result(archive(attempt=1)), "UNKNOWN")
        self.assertEqual(result(b"invalid"), "UNKNOWN")
        self.assertEqual(result(error=Error("denied")), "UNKNOWN")
        row["conclusion"] = check["conclusion"] = "failure"
        self.assertEqual(result(), "FAILED")
        item["expired"] = True
        self.assertEqual(result(), "UNKNOWN")
        item["expired"] = False
        clone["conclusion"] = "failure"
        self.assertEqual(result(), "UNKNOWN")
        clone["conclusion"] = "success"
        check["conclusion"] = "skipped"
        self.assertEqual(result(), "UNKNOWN")
