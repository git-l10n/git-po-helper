import unittest
from copy import deepcopy
from unittest.mock import call, patch

from pr_tools.actions import MANUAL, RUNS, WORKFLOW, snapshot
from pr_tools.common import Error
from pr_tools.runs import CheckBatch, Selection, decide, select, validate_history_run

MASTER = "a" * 40
HEAD = "b" * 40
PR = dict(
    number=3,
    merged=False,
    state="open",
    base=dict(repo=dict(full_name="a/x"), ref="master", sha=MASTER),
    head=dict(ref="topic", sha=HEAD, repo=dict(full_name="b/x")),
)
OTHER = dict(PR, number=4)


def run(uid, **changes):
    return (
        dict(
            id=uid,
            created_at="2026-12-15T23:56:00Z",
            run_number=uid,
            run_attempt=1,
            repository=dict(full_name="a/x"),
            workflow_id=1,
            event="pull_request_target",
            head_repository=dict(full_name="b/x"),
            head_branch="topic",
            head_sha=HEAD,
            pull_requests=[PR],
            status="completed",
            conclusion="success",
            html_url=f"https://github.com/a/x/actions/runs/{uid}",
        )
        | changes
    )


class HistoryTest(unittest.TestCase):
    def check_page(self, rows, total=None, evaluate=select, error=None):
        page = dict(
            workflow_runs=rows, total_count=len(rows) if total is None else total
        )
        responses = {
            "pulls/3": PR,
            WORKFLOW: dict(id=1, state="active"),
            MANUAL: (
                dict(total_count=0, workflow_runs=[]),
                {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"},
            ),
            RUNS: (page, {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"}),
            "git/ref/heads/master": dict(object=dict(sha=MASTER)),
        }

        def fetch(repo, endpoint, **kwargs):
            if endpoint == RUNS and error:
                raise error
            return responses[endpoint]

        with (
            patch("pr_tools.actions.api", side_effect=fetch) as api,
            patch(
                "builtins.open", side_effect=AssertionError("unexpected file access")
            ),
        ):
            if error:
                with self.assertRaises(Error) as failure:
                    snapshot("a/x", 3)
                self.assertIs(failure.exception, error)
                self.assertIn(call("a/x", RUNS, headers=True), api.call_args_list)
                endpoints = [c.args[1] for c in api.call_args_list]
                self.assertLessEqual(set(endpoints), responses.keys())
                self.assertEqual(len(endpoints), len(set(endpoints)))
                return
            _, snap = snapshot("a/x", 3)
            result = evaluate(snap)
            self.assertCountEqual(
                api.call_args_list,
                [
                    call("a/x", "pulls/3"),
                    call("a/x", WORKFLOW),
                    call("a/x", RUNS, headers=True),
                    call("a/x", MANUAL, headers=True),
                    call("a/x", "git/ref/heads/master", timeout=15),
                ],
            )
            return result

    def test_batch_sources_share_validated_history(self):
        other = dict(OTHER, head=dict(PR["head"], repo=dict(full_name="c/x")))
        rows = [
            run(1, pull_requests=[]),
            run(
                2,
                pull_requests=[],
                head_repository=other["head"]["repo"],
                conclusion="failure",
            ),
        ]
        original = deepcopy(rows)
        replies = {
            "pulls/3": PR,
            "pulls/4": other,
            "git/ref/heads/master": dict(object=dict(sha=MASTER)),
            WORKFLOW: dict(id=1, state="active"),
            MANUAL: (
                dict(total_count=0, workflow_runs=[]),
                {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"},
            ),
            RUNS: (
                dict(total_count=2, workflow_runs=rows),
                {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"},
            ),
        }
        batch = CheckBatch("a/x", [3, 4], 0)
        with (
            patch(
                "pr_tools.actions.api",
                side_effect=lambda repo, path, **kw: replies[path],
            ),
            patch(
                "pr_tools.runs.validate_history_run", wraps=validate_history_run
            ) as validate,
        ):
            first, successful = batch.check(3)
            second, failed = batch.check(4)
            self.assertEqual(successful.result, "SUCCESS")
            self.assertEqual(failed.result, "FAILED")
            self.assertIs(first.runs, second.runs)
            self.assertEqual(validate.call_count, 2)
            self.assertEqual(original, rows)

    def test_mixed_history(self):
        snap = self.check_page([run(1)], evaluate=lambda s: s)
        row = run(
            2,
            event="workflow_dispatch",
            display_title="L10n retest PR #3",
            head_branch="master",
            head_sha=MASTER,
            status="queued",
            conclusion=None,
        )
        del row["pull_requests"], row["head_repository"]
        snap.manual.runs = [row]
        self.assertEqual(decide(snap).result, "QUEUED")
        for update, expected in [
            (dict(display_title="L10n retest PR #30"), "RECENT"),
            (dict(head_sha=HEAD), "OUTDATED"),
            (dict(status="in_progress"), "IN-PROGRESS"),
            (dict(status="completed", conclusion="cancelled"), "CANCELLED"),
            (dict(created_at="2026-12-15T22:00:00Z"), "EXPIRED"),
        ]:
            snap.manual.runs = [row, dict(row, run_attempt=2, **update)]
            self.assertEqual(decide(snap).result, expected)
        snap.runs = []
        snap.manual.runs = []
        snap.manual.total = 101
        self.assertEqual(decide(snap).result, "UNKNOWN")

    def test_ownership(self):
        old = run(
            101,
            head_sha="c" * 40,
            pull_requests=[dict(PR, head=dict(PR["head"], sha="c" * 40))],
        )
        self.assertEqual(self.check_page([old]), Selection(old))
        good = run(102, updated_at="2026-12-17T00:00:00Z")
        snap = self.check_page([good], evaluate=lambda snap: snap)
        for change in (
            dict(repository=dict(full_name="c/x")),
            dict(workflow_id=2),
            dict(event="push"),
        ):
            snap.runs = [good, run(103, **change)]
            self.assertEqual(select(snap), Selection(good))
        for change, reason in [
            (dict(pull_requests=[OTHER]), None),
            (dict(pull_requests=[], head_repository=dict(full_name="c/x")), None),
            (dict(pull_requests=[], head_branch="next"), None),
            (dict(pull_requests=[], head_sha="c" * 40), None),
            (dict(head_repository=dict(full_name="c/x")), "conflicting source"),
            (dict(pull_requests=[PR, OTHER]), "ambiguous PR association"),
            (dict(pull_requests=[PR, {}]), "ambiguous PR association"),
            (
                dict(pull_requests=[PR, old["pull_requests"][0]]),
                "ambiguous PR association",
            ),
        ]:
            with self.subTest(change=change):
                latest = run(103, updated_at="2026-12-16T00:00:00Z", **change)
                expected = Selection(latest, reason) if reason else Selection(good)
                self.assertEqual(self.check_page([good, latest, old]), expected)

    def test_reruns_and_conflicts(self):
        prev, first = run(102), run(103)
        failed = run(103, run_attempt=2, conclusion="failure")
        for row, expected in [
            (failed, Selection(failed)),
            (dict(failed, pull_requests=[OTHER]), Selection(prev)),
            (
                dict(failed, pull_requests=[]),
                Selection(dict(failed, pull_requests=[])),
            ),
            (run(104, run_number=103), Selection(reason="conflicting run IDs")),
            (
                run(103, conclusion="failure"),
                Selection(reason="conflicting attempt data"),
            ),
            (
                run(103, pull_requests=[OTHER]),
                Selection(reason="conflicting attempt data"),
            ),
        ]:
            for rows in ([row, prev, first], [first, prev, row]):
                with self.subTest(row=row):
                    self.assertEqual(self.check_page(rows), expected)
        self.assertEqual(self.check_page([first, first], 1), Selection(first))

    def test_attempt_identity(self):
        for change in [
            dict(event="push"),
            dict(workflow_id=2),
            dict(repository=dict(full_name="c/x")),
        ]:
            later = run(1, run_attempt=2, **change)
            for rows in ([run(1), later], [later, run(1)]):
                with self.subTest(rows=rows), self.assertRaises(Error):
                    self.check_page(rows)

    def test_invalid_rows_before_filtering(self):
        for rows in [
            [run(1, head_sha=False, pull_requests=[OTHER])],
            [run(1, head_sha=False, event="push")],
            [run(1, head_sha=False), run(1, run_attempt=2)],
        ]:
            with self.subTest(rows=rows), self.assertRaises(Error):
                self.check_page(rows)
        for bad in [
            run(1, run_attempt=True),
            run(1, workflow_id=1.0),
            run(1, pull_requests=[dict(PR, number=3.0)]),
        ]:
            for rows in ([run(1), bad], [bad, run(1)]):
                with self.subTest(rows=rows), self.assertRaises(Error):
                    self.check_page(rows, 1)

    def test_limit(self):
        rows = [run(i, pull_requests=[OTHER]) for i in range(1, 101)]
        self.assertEqual(self.check_page([]), Selection())
        self.assertEqual(self.check_page(rows), Selection())
        self.assertEqual(
            self.check_page(rows, 101), Selection(reason="truncated history")
        )
        self.assertEqual(
            self.check_page([run(101), *rows[1:]], 101), Selection(run(101))
        )

    def test_errors(self):
        for rows, count in [
            ([], -1),
            ([run(1)], True),
            ([run(1)], 1.0),
            ([], 1),
            ([run(1), run(1)], 2),
            ([run(1)], 101),
            ({}, 0),
            ([run(1, html_url=run(2)["html_url"])], 1),
            ([run(1, html_url=run(1)["html_url"] + "?bad"), run(2)], 2),
            ([run(1, run_attempt=False)], 1),
            ([run(1, head_sha=False)], 1),
            ([run(1, head_branch=[])], 1),
            ([run(1, pull_requests=None)], 1),
        ]:
            with self.subTest(rows=rows, count=count), self.assertRaises(Error):
                self.check_page(rows, count)
        for error in (Error("denied", 403), Error("timeout"), Error("network", 503)):
            self.check_page([], error=error)

    def test_invalid_state_before_trust(self):
        for bad in [run(1, status={}), run(1, conclusion=[])]:
            with self.subTest(run=bad), self.assertRaises(Error):
                self.check_page([bad], evaluate=decide)

    def test_time_window(self):
        for links in ([PR], []):
            for created, result in [
                ("2026-12-16T00:00:00Z", "RECENT"),
                ("2026-12-16T07:50:00+08:00", "RECENT"),
                ("2026-12-15T23:49:59Z", "EXPIRED"),
                ("2026-12-16T00:00:01Z", "UNKNOWN"),
                ("2026-12-15T23:55:00", "UNKNOWN"),
                ("bad", "UNKNOWN"),
                (None, "UNKNOWN"),
            ]:
                with self.subTest(links=links, created=created):
                    row = run(
                        1,
                        pull_requests=links,
                        created_at=created,
                        run_attempt=2,
                        updated_at="2026-12-16T00:00:00Z",
                    )
                    decision = self.check_page([row], evaluate=decide)
                    self.assertEqual(decision.result, result)
                    self.assertEqual(decision.skip, result in ("RECENT", "FAILED"))

    def test_custom_window(self):
        for links in ([PR], []):
            for second, result, age in [
                ("31", "RECENT", "29"),
                ("30", "RECENT", "30"),
                ("29.999999", "EXPIRED", "30.000001"),
                ("29", "EXPIRED", "31"),
            ]:
                row = run(
                    1,
                    pull_requests=links,
                    created_at=f"2026-12-15T23:59:{second}Z",
                    run_attempt=2,
                    updated_at="2026-12-16T00:00:00Z",
                )
                decision = self.check_page(
                    [row, dict(row, run_attempt=1)],
                    evaluate=lambda snap: decide(snap, 30),
                )
                self.assertEqual(decision.result, result)
                self.assertIn(f"created 0m {age}s ago", decision.reason)
                self.assertIn("30", decision.reason)
            conflict = run(1, pull_requests=links, head_branch="other")
            for limit in (0, 30):
                decision = self.check_page(
                    [conflict], evaluate=lambda snap, limit=limit: decide(snap, limit)
                )
                self.assertEqual(decision.result, "UNKNOWN" if links else "NOT-FOUND")

    def test_current_results(self):
        for status, conclusion, result, skip in [
            ("completed", "success", "RECENT", True),
            ("in_progress", None, "IN-PROGRESS", True),
            ("queued", None, "QUEUED", True),
            ("waiting", None, "QUEUED", True),
            ("requested", None, "QUEUED", True),
            ("pending", None, "QUEUED", True),
            ("completed", "failure", "FAILED", True),
            ("completed", "timed_out", "TIMED-OUT", False),
            ("completed", "cancelled", "CANCELLED", False),
            ("completed", "neutral", "UNKNOWN", False),
            ("queued", "failure", "UNKNOWN", False),
            ("other", None, "UNKNOWN", False),
        ]:
            with self.subTest(status=status, conclusion=conclusion):
                latest = run(103, status=status, conclusion=conclusion)
                decision = self.check_page([latest, run(102)], evaluate=decide)
                self.assertEqual(decision.run, latest)
                self.assertEqual(decision.result, result)
                self.assertEqual(decision.skip, skip)
                self.assertEqual(decision.verification, "PR link + time")
                unlinked = self.check_page(
                    [dict(latest, pull_requests=[])], evaluate=decide
                )
                self.assertEqual((unlinked.result, unlinked.skip), (result, skip))
                self.assertIn("base unverified", unlinked.verification)
                self.assertTrue(decision.reason)
                for links in ([PR], []):
                    row = dict(latest, pull_requests=links)
                    del row["created_at"]
                    unlimited = self.check_page(
                        [row], evaluate=lambda snap: decide(snap, 0)
                    )
                    self.assertEqual(
                        unlimited.result, "SUCCESS" if result == "RECENT" else result
                    )
                    self.assertEqual(unlimited.skip, skip)
                    self.assertIn("no age limit", unlimited.reason)
                    self.assertNotIn("time", unlimited.verification)
                    if not links:
                        self.assertIn("base unverified", unlimited.verification)

    def test_latest_evidence(self):
        old = "c" * 40
        head = dict(PR, head=dict(PR["head"], sha=old))
        base = dict(PR, base=dict(PR["base"], sha=old))
        good = run(102)
        previous = run(101, head_sha=old, pull_requests=[head])
        for latest, result, level in [
            (run(103, pull_requests=[base]), "RECENT", "PR link + time"),
            (
                run(103, pull_requests=[dict(PR, base=dict(ref="master"))]),
                "RECENT",
                "PR link + time",
            ),
            (run(103, head_sha=old, pull_requests=[head]), "OUTDATED", "PR link"),
            (run(103, pull_requests=[OTHER]), "RECENT", "PR link + time"),
            (run(103, conclusion="failure"), "FAILED", "PR link + time"),
            (run(102, run_attempt=2, conclusion="failure"), "FAILED", "PR link + time"),
            (run(102, conclusion="failure"), "UNKNOWN", "unknown"),
            (run(103, run_number=102), "UNKNOWN", "unknown"),
            (run(103, pull_requests=[]), "RECENT", "source + time (base unverified)"),
            (run(103, pull_requests=[PR, OTHER]), "UNKNOWN", "unknown"),
            (run(103, head_repository=dict(full_name="c/x")), "UNKNOWN", "unknown"),
            (run(103, pull_requests=[head]), "UNKNOWN", "unknown"),
            (run(103, pull_requests=[dict(number=3)]), "UNKNOWN", "unknown"),
            (
                run(103, pull_requests=[dict(PR, base=dict(ref="next", sha=MASTER))]),
                "UNKNOWN",
                "unknown",
            ),
            (
                run(
                    103,
                    pull_requests=[
                        dict(PR, head=dict(PR["head"], repo=dict(full_name="c/x")))
                    ],
                ),
                "UNKNOWN",
                "unknown",
            ),
        ]:
            for rows in ([good, latest, previous], [latest, previous, good]):
                with self.subTest(rows=rows):
                    decision = self.check_page(rows, evaluate=decide)
                    self.assertEqual(decision.result, result)
                    self.assertEqual(decision.verification, level)
                    self.assertEqual(decision.skip, result in ("RECENT", "FAILED"))

    def test_history_boundary(self):
        rows = [run(i, pull_requests=[OTHER]) for i in range(1, 101)]
        self.assertEqual(self.check_page(rows, 100, decide).result, "NOT-FOUND")
        self.assertEqual(self.check_page(rows, 101, decide).result, "UNKNOWN")
        self.assertEqual(
            self.check_page([run(101), *rows[1:]], 101, decide).result, "RECENT"
        )
