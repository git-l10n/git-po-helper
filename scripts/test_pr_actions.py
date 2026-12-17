import unittest
from unittest.mock import patch

from pr_actions import Error, snapshot


class ActionsTest(unittest.TestCase):
    def setUp(self):
        self.master = {"object": {"sha": "a" * 40}}
        self.pr = dict(number=3, state="open", base=dict(ref="master", sha="a" * 40),
                       head=dict(ref="topic", sha="b" * 40, repo=dict(full_name="b/x")))
        self.page = (dict(total_count=1, workflow_runs=[dict(id=20, run_number=10)]),
                     {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"})
        self.workflow = dict(state="active", id=1)
        with patch("pr_actions.api", side_effect=[self.workflow, self.page, self.master]):
            self.snap = snapshot("a/x", 3, self.pr)
        self.url = "https://github.com/a/x/actions/runs/21"
        self.run = dict(id=21, workflow_id=1, event="pull_request_target",
                        repository=dict(full_name="a/x"), run_number=11, run_attempt=1,
                        head_repository=dict(full_name="b/x"), head_branch="topic",
                        head_sha="b" * 40, created_at="2026-12-16T00:00:01Z",
                        pull_requests=[], html_url=self.url)

    def test_snapshot(self):
        with patch("pr_actions.api", side_effect=Error("denied", 403)):
            with self.assertRaises(Error):
                snapshot("a/x", 3, self.pr)
        with patch("pr_actions.api", return_value=self.master):
            self.snap.verify(self.pr, 5)
            with self.assertRaises(Error):
                self.snap.verify(dict(self.pr, head=dict(self.pr["head"], ref="new")), 5)
            self.master["object"]["sha"] = "c" * 40
            with self.assertRaises(Error):
                self.snap.verify(self.pr, 5)

    def test_match(self):
        for key, value in dict(id=20, run_number=10, run_attempt=2, workflow_id=2,
                               event="push", head_branch="other", head_sha="c" * 40,
                               head_repository=dict(full_name="c/x"),
                               created_at="2026-12-15T23:59:59Z",
                               pull_requests=[dict(self.pr, number=2)]).items():
            self.assertIsNone(self.snap.match([dict(self.run, **{key: value})]), key)
        self.assertEqual(self.snap.match([self.run]), ("indirect", self.url))
        self.run["pull_requests"] = [self.pr]
        self.assertEqual(self.snap.match([self.run]), ("direct", self.url))
        with self.assertRaisesRegex(Error, "ambiguous"):
            self.snap.match([self.run, dict(self.run, id=22, html_url=self.url[:-1]+"2")])
        for change in (dict(html_url=self.url+"?bad"), dict(pull_requests=None)):
            with self.assertRaises(Error):
                self.snap.match([dict(self.run, **change)])
