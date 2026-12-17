import unittest
from datetime import datetime
from unittest.mock import patch

from pr_tools.actions import LATEST, RUNS, WORKFLOW, Error, poll, snapshot


class ActionsTest(unittest.TestCase):
    def setUp(self):
        self.master = {"object": {"sha": "a" * 40}}
        self.pr = dict(
            number=3,
            merged=False,
            state="open",
            base=dict(repo=dict(full_name="a/x"), ref="master", sha="a" * 40),
            head=dict(ref="topic", sha="b" * 40, repo=dict(full_name="b/x")),
        )
        self.page = (
            dict(
                total_count=1,
                workflow_runs=[
                    dict(
                        id=20,
                        run_number=10,
                        repository=dict(full_name="A/X"),
                        workflow_id=1,
                        event="pull_request_target",
                    )
                ],
            ),
            {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"},
        )
        self.workflow = dict(state="active", id=1)
        replies = {
            "pulls/3": self.pr,
            WORKFLOW: self.workflow,
            RUNS: self.page,
            "git/ref/heads/master": self.master,
        }
        with patch(
            "pr_tools.actions.api",
            side_effect=lambda repo, endpoint, **kw: replies[endpoint],
        ):
            _, self.snap = snapshot("a/x", 3)
        self.url = "https://github.com/a/x/actions/runs/21"
        self.run = dict(
            id=21,
            workflow_id=1,
            event="pull_request_target",
            repository=dict(full_name="a/x"),
            run_number=11,
            run_attempt=1,
            head_repository=dict(full_name="b/x"),
            head_branch="topic",
            head_sha="b" * 40,
            created_at="2026-12-16T00:00:01Z",
            pull_requests=[],
            html_url=self.url,
        )

    def filtered_snapshot(self, filtered, extras, now):
        endpoint = RUNS + "&created=%3E%3D2026-12-15T23%3A59%3A30Z"
        replies = {
            "pulls/3": self.pr,
            WORKFLOW: self.workflow,
            "git/ref/heads/master": self.master,
            endpoint: filtered,
            **extras,
        }
        with (
            patch(
                "pr_tools.actions.api",
                side_effect=lambda repo, path, **kw: replies[path],
            ) as api,
            patch("pr_tools.actions._utcnow", return_value=datetime.fromisoformat(now)),
        ):
            _, snap = snapshot("a/x", 3, max_age=30, writing=True)
        self.assertCountEqual([c.args[1] for c in api.call_args_list], replies.keys())
        return snap

    def test_clock_skew(self):
        empty = dict(total_count=0, workflow_runs=[])
        # Ahead by 61 seconds, so the filtered result misses one second.
        snap = self.filtered_snapshot(
            (empty, {"Date": "Tue, 15 Dec 2026 23:59:59 GMT"}),
            {RUNS: self.page},
            "2026-12-16T00:01:00Z",
        )
        self.assertEqual(snap.since, self.snap.since)
        self.assertEqual(snap.latest, 10)

    def test_probe_cutoff(self):
        old = dict(self.run, created_at="2026-12-15T23:00:00Z")
        page = (
            dict(total_count=50, workflow_runs=[old]),
            {"Date": "Wed, 16 Dec 2026 00:00:01 GMT"},
        )
        snap = self.filtered_snapshot(
            (dict(total_count=0, workflow_runs=[]), self.page[1]),
            {LATEST: page},
            "2026-12-16T00:01:00.999Z",
        )
        self.assertEqual(snap.since, datetime.fromisoformat(self.run["created_at"]))
        fresh = dict(self.run, id=22, run_number=12, html_url=self.url[:-1] + "2")
        self.assertIsNone(snap.match([dict(fresh, id=21), dict(fresh, run_number=11)]))
        self.assertEqual(snap.match([fresh]), ("indirect", fresh["html_url"]))
        old["html_url"] = "unsafe"
        old["created_at"] = self.run["created_at"]
        with self.assertRaisesRegex(Error, "invalid run history"):
            self.filtered_snapshot(
                (dict(total_count=0, workflow_runs=[]), self.page[1]),
                {LATEST: page},
                "2026-12-16T00:01:00Z",
            )

    def test_snapshot(self):
        with patch("pr_tools.actions.api", side_effect=Error("denied", 403)):
            with self.assertRaises(Error):
                snapshot("a/x", 3)
        with patch("pr_tools.actions.api", return_value=self.master):
            self.snap.verify(self.pr, 5)
            with self.assertRaises(Error):
                self.snap.verify(
                    dict(self.pr, head=dict(self.pr["head"], ref="new")), 5
                )
            self.master["object"]["sha"] = "c" * 40
            with self.assertRaises(Error):
                self.snap.verify(self.pr, 5)

    def test_match(self):
        for key, value in dict(
            id=20,
            run_number=10,
            run_attempt=2,
            workflow_id=2,
            event="push",
            head_branch="other",
            head_sha="c" * 40,
            head_repository=dict(full_name="c/x"),
            created_at="2026-12-15T23:59:59Z",
            pull_requests=[dict(self.pr, number=2)],
        ).items():
            self.assertIsNone(self.snap.match([dict(self.run, **{key: value})]), key)
        self.assertEqual(self.snap.match([self.run]), ("indirect", self.url))
        self.run["pull_requests"] = [self.pr]
        self.assertEqual(self.snap.match([self.run]), ("direct", self.url))
        with self.assertRaisesRegex(Error, "ambiguous"):
            self.snap.match(
                [self.run, dict(self.run, id=22, html_url=self.url[:-1] + "2")]
            )
        for change in (dict(html_url=self.url + "?bad"), dict(pull_requests=None)):
            with self.assertRaises(Error):
                self.snap.match([dict(self.run, **change)])

    def clock(self):
        self.now = 0

        def sleep(seconds):
            self.now += seconds

        self.enterContext(patch("pr_tools.actions.time.monotonic", lambda: self.now))
        self.enterContext(patch("pr_tools.actions.time.sleep", sleep))

    def test_poll(self):
        self.clock()
        for mode, links, status in (
            ("direct", [self.pr], "queued"),
            ("indirect", [], "completed"),
        ):
            run = dict(self.run, pull_requests=links, status=status)
            results = [
                self.master,
                Error("network"),
                Error("retry", 503),
                dict(total_count=0, workflow_runs=[]),
                dict(total_count=1, workflow_runs=[run]),
            ]
            start = self.now
            with patch("pr_tools.actions.api", side_effect=results) as api:
                self.assertEqual(poll(self.snap, self.pr), (mode, self.url))
            self.assertEqual(self.now - start, 9)
            self.assertIn(
                "created=%3E%3D2026-12-16T00%3A00%3A00Z", api.call_args.args[1]
            )
            self.assertTrue(all("method" not in c.kwargs for c in api.call_args_list))

    def test_pages(self):
        self.clock()
        old = [dict(id=i, run_number=1) for i in range(100, 200)]
        first = dict(total_count=101, workflow_runs=old)
        duplicate = dict(total_count=101, workflow_runs=old[:1])
        last = dict(total_count=101, workflow_runs=[self.run])
        results = [self.master, first, duplicate, first, last]
        with patch("pr_tools.actions.api", side_effect=results) as api:
            self.assertEqual(poll(self.snap, self.pr), ("indirect", self.url))
            self.assertIn("page=2", api.call_args.args[1])
        self.assertEqual(self.now, 3)

    def test_deadline(self):
        self.clock()

        def slow(repo, path, timeout):
            self.assertEqual(timeout, min(15, 60 - self.now))
            self.now += timeout
            if path.startswith("git/"):
                return self.master
            return dict(total_count=2, workflow_runs=[self.run])

        with patch("pr_tools.actions.api", side_effect=slow):
            with self.assertRaisesRegex(Error, "timed out"):
                poll(self.snap, self.pr)
        self.assertEqual(self.now, 60)

    def test_stop_polling(self):
        self.clock()
        for failure, kind in [
            (Error("denied", 403), Error),
            (KeyboardInterrupt(), KeyboardInterrupt),
            (dict(total_count=1001, workflow_runs=[]), Error),
        ]:
            with patch("pr_tools.actions.api", side_effect=[self.master, failure]):
                with self.assertRaises(kind):
                    poll(self.snap, self.pr)
        self.assertEqual(self.now, 0)
