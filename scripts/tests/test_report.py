import io
import unittest
from contextlib import redirect_stderr, redirect_stdout
from datetime import datetime
from types import SimpleNamespace

from pr_tools.report import check_status, report_check
from pr_tools.runs import Decision

MASTER = "a" * 40
HEAD = "b" * 40
SNAP = SimpleNamespace(
    since=datetime.fromisoformat("2026-12-16T12:00:00Z"),
    repo="a/x",
    number=3,
    pr_base=MASTER,
    target_ref="master",
    source=("b/x", "topic", HEAD),
)
URL = "https://github.com/a/x/actions/runs/99"
RUN = dict(
    id=99,
    run_number=17,
    html_url=URL,
    status="completed",
    conclusion="success",
    pull_requests=[dict(number=3, base=dict(sha=MASTER), head=dict(sha=HEAD))],
)


class ReportTest(unittest.TestCase):
    def render(self, decision):
        with (
            redirect_stdout(io.StringIO()) as out,
            redirect_stderr(io.StringIO()) as err,
        ):
            status = report_check(SNAP, decision)
        return status, out.getvalue(), err.getvalue()

    def test_verified(self):
        status, out, err = self.render(
            Decision("RECENT", "recent build succeeded", RUN, "direct")
        )
        self.assertEqual((status, err), (3, ""))
        self.assertEqual(
            out,
            "Snapshot: 2026-12-16T12:00:00+00:00\n"
            f"PR: a/x #3\nTarget: master\nPR base: {MASTER}\nHead: {HEAD}\nRun: 17\n"
            f"Status: completed\nConclusion: success\nRun base: {MASTER}\nRun head: {HEAD}\n"
            f"Verification: direct\nResult: RECENT\nReason: recent build succeeded\nURL: {URL}\n\n",
        )

    def test_age_reasons(self):
        for result, reason, code in [
            ("SUCCESS", "build succeeded (no age limit)", 3),
            ("EXPIRED", "outside the 30-second window", 0),
            ("UNKNOWN", "unrecognized run state (no age limit)", 0),
        ]:
            status, out, err = self.render(Decision(result, reason, RUN))
            self.assertEqual(status, code)
            self.assertIn(f"Result: {result}\nReason: {reason}", out)
            if result == "UNKNOWN":
                self.assertIn("warning:", err)
                self.assertIn(reason, err)
            else:
                self.assertEqual(err, "")

    def test_missing(self):
        status, out, err = self.render(Decision("NOT-FOUND", "no related run"))
        self.assertEqual((status, err), (0, ""))
        self.assertIn(
            "Run: -\nStatus: -\nConclusion: -\nRun base: -\nRun head: -\n", out
        )
        self.assertIn("URL: -\n", out)

    def test_candidate(self):
        run = dict(
            RUN, pull_requests=[], status="completed\nResult: VERIFIED", conclusion=None
        )
        status, out, err = self.render(Decision("UNKNOWN", "no PR association", run))
        self.assertEqual(status, 0)
        self.assertIn(
            "Run: 17\nStatus: -\nConclusion: -\nRun base: -\nRun head: -\nVerification: unknown\nResult: UNKNOWN",
            out,
        )
        self.assertIn("warning: a/x #3 UNKNOWN: no PR association", err)
        self.assertNotIn("warning", out)

    def test_unsafe_url(self):
        with self.assertRaises(ValueError):
            self.render(
                Decision("UNKNOWN", "candidate", dict(RUN, html_url=URL + "?secret"))
            )

    def test_batch(self):
        self.assertEqual(check_status([3, 3]), 3)
        self.assertEqual(check_status([3, 0, 3]), 0)

        def statuses(failure):
            yield from [3, 0, failure]
            self.fail("checked another PR after failure")

        for failure in (1, 130):
            self.assertEqual(check_status(statuses(failure)), failure)
