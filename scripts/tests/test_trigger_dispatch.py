import io
import runpy
import sys
import unittest
from unittest.mock import patch

from pr_tools import actions, common, dispatch, restore

from .test_dispatch import REPLY, RUN, URL
from .test_pr_trigger import (
    BASE,
    MASTER,
    NOW,
    OPEN,
    REPO,
    SOURCE,
    SUCCESS,
    WORKFLOW,
    baseline,
)


class TriggerDispatchTest(unittest.TestCase):
    def invoke(
        self,
        flags=(),
        prs=(OPEN,),
        answers=(True,),
        runs=(),
        failure=None,
        run=None,
        numbers=("1",),
        masters=None,
    ):
        events = self.events = []
        pulls = iter(prs)
        answers = iter(answers)

        def api(repo, path, **kw):
            events.append((path, kw))
            if path.startswith("pulls/"):
                return next(pulls)
            if path.startswith(actions.MANUAL):
                return baseline()[1]
            if path.startswith(actions.RUNS_PATH):
                return baseline(runs=runs)[1]
            if path == actions.WORKFLOW:
                return WORKFLOW
            if path == "git/ref/heads/master":
                return baseline(master=next(masters) if masters else MASTER)[2]
            if failure and failure[0] == path:
                raise failure[1]
            if path.endswith("/comments"):
                return {"html_url": f"https://github.com/{REPO}/pull/1#issuecomment-5"}
            if path.endswith("/dispatches"):
                if kw["data"]["inputs"]["pr"] == "2":
                    return dict(
                        REPLY,
                        workflow_run_id=124,
                        html_url=URL[:-1] + "4",
                        run_url=REPLY["run_url"][:-1] + "4",
                    )
                return REPLY
            if path == "actions/runs/124":
                return dict(
                    RUN,
                    id=124,
                    html_url=URL[:-1] + "4",
                    display_title="L10n retest PR #2",
                    head_sha=MASTER,
                )
            if path == "actions/runs/123":
                return run or RUN | {"head_sha": MASTER}
            raise AssertionError(path)

        def confirm(*args, **kwargs):
            events.append(("confirm", args))
            return next(answers)

        script = common.SCRIPTS_DIR / "pr-trigger.py"
        with (
            patch.object(common, "repository", return_value=REPO),
            patch("subprocess.run", side_effect=AssertionError("unexpected gh call")),
            patch.object(common, "api", api),
            patch.object(actions, "api", api),
            patch.object(actions, "_utcnow", return_value=NOW),
            patch.object(dispatch, "api", api),
            patch.object(
                restore,
                "close_and_reopen",
                side_effect=lambda *args: events.append(("close", args)),
            ),
            patch.object(actions, "poll", return_value=("direct", URL)),
            patch("pr_tools.confirm.confirm", confirm),
            patch.object(sys, "argv", [str(script), "--trigger", *flags, *numbers]),
            patch.object(sys, "stdout", io.StringIO()) as out,
            patch.object(sys, "stderr", io.StringIO()) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(str(script), run_name="__main__")
        self.paths = [p for p, _ in events]
        self.out, self.err = out.getvalue(), err.getvalue()
        return result.exception.code

    def test_stale_pr_base(self):
        # PR #956 advertised an older base even though it still targeted master.
        stale = dict(OPEN, base=dict(BASE, sha="9a6d87d9533a" + "0" * 28))
        for flags in ([], ["--no-check"], ["--yes"], ["--yes", "--no-check"]):
            with self.subTest(flags=flags):
                self.assertEqual(self.invoke(flags, [stale] * 3), 0, self.err)
                if "--yes" not in flags:
                    body = self.events[self.paths.index("confirm")][1][0]
                    self.assertIn("Target: master " + MASTER, body)
                self.assertEqual(
                    self.paths[-3:],
                    [
                        "issues/1/comments",
                        actions.WORKFLOW + "/dispatches",
                        "actions/runs/123",
                    ],
                )
                self.assertNotIn("master changed", self.err)

    def test_live_master_changes_before_write(self):
        for value, reason in [
            ("c" * 40, "master changed"),
            ("broken", "invalid refs/heads/master"),
        ]:
            self.assertEqual(
                self.invoke(prs=[OPEN] * 3, masters=iter([MASTER, MASTER, value])), 1
            )
            self.assertIn(reason, self.err)
            self.assertNotIn("issues/1/comments", self.paths)
            self.assertNotIn(actions.WORKFLOW + "/dispatches", self.paths)

    def test_batch(self):
        second = dict(OPEN, number=2)
        self.assertEqual(
            self.invoke(
                ["--yes", "-q"], [OPEN, OPEN, second, second], numbers=("1", "01", "2")
            ),
            0,
            self.err,
        )
        self.assertEqual(self.out.splitlines(), [URL, URL[:-1] + "4"])
        for number in ("1", "2"):
            path = f"issues/{number}/comments"
            self.assertEqual(self.paths.count(path), 1)
            post = self.events[self.paths.index(path) + 1]
            self.assertEqual(post[0], actions.WORKFLOW + "/dispatches")
            self.assertEqual(post[1]["data"]["inputs"], {"pr": number})

    def test_created_comment_with_unreadable_receipt(self):
        self.assertEqual(
            self.invoke(
                ["--yes"],
                [OPEN] * 2,
                failure=("issues/1/comments", common.InvalidJSON("invalid JSON", 201)),
            ),
            0,
        )
        self.assertEqual(self.paths[-2], actions.WORKFLOW + "/dispatches")

    def test_order(self):
        for flags in ([], ["--yes"], ["--no-check"], ["--yes", "--no-check"]):
            count = 2 if "--yes" in flags or "--no-check" in flags else 3
            self.assertEqual(self.invoke(flags, [OPEN] * count), 0, self.err)
            self.assertEqual(
                self.paths[-3:],
                [
                    "issues/1/comments",
                    actions.WORKFLOW + "/dispatches",
                    "actions/runs/123",
                ],
            )
            self.assertEqual(
                self.events[-3][1], dict(method="POST", data={"body": "/retest"})
            )
            self.assertEqual(self.paths.count("issues/1/comments"), 1)
            self.assertNotIn("close", self.paths)
            self.assertEqual("confirm" in self.paths, "--yes" not in flags)
            if "--no-check" in flags:
                self.assertFalse(any("/runs?" in p for p in self.paths))
        self.assertEqual(self.invoke(["--no-comment", "--yes", "-q"], [OPEN] * 2), 0)
        self.assertNotIn("issues/1/comments", self.paths)
        self.assertEqual(self.out, URL + "\n")
        self.assertEqual(self.invoke(["--use-close-reopen", "--yes"]), 0)
        self.assertEqual(self.paths[-2:], ["issues/1/comments", "close"])

    def test_no_write(self):
        for kwargs, code in [
            (dict(answers=[False]), 0),
            (dict(runs=[SUCCESS]), 0),
            (dict(prs=[OPEN, dict(OPEN, state="closed")]), 1),
            (dict(prs=[OPEN, dict(OPEN, base=dict(BASE, ref="other"))]), 1),
            (dict(prs=[OPEN, OPEN, dict(OPEN, state="closed")]), 1),
            (dict(answers=[None]), 1),
        ]:
            self.assertEqual(self.invoke(**kwargs), code)
            self.assertNotIn("issues/1/comments", self.paths)
            self.assertNotIn(actions.WORKFLOW + "/dispatches", self.paths)

    def test_head_change(self):
        new = dict(OPEN, head=dict(SOURCE, sha="c" * 40))
        self.assertEqual(self.invoke(prs=[OPEN] + [new] * 5, answers=[True, False]), 0)
        self.assertEqual(self.paths.count("confirm"), 2)
        self.assertNotIn("issues/1/comments", self.paths)

    def test_verification_diagnostics(self):
        self.assertEqual(self.invoke(["--yes", "-q"], [OPEN] * 2, run=RUN), 0)
        self.assertEqual(self.out, URL + "\n")
        self.assertIn(MASTER, self.err)
        self.assertIn(RUN["head_sha"], self.err)
        for path, failure, code in [
            (actions.WORKFLOW + "/dispatches", KeyboardInterrupt(), 130),
            ("actions/runs/123", KeyboardInterrupt(), 130),
            ("actions/runs/123", common.Error("denied", 403), 1),
        ]:
            self.assertEqual(
                self.invoke(["--yes", "-q"], [OPEN] * 2, failure=(path, failure)), code
            )
            self.assertEqual(self.out, "")
            self.assertIn("#issuecomment-5", self.err)
            self.assertIn(URL if path.endswith("123") else "check Actions", self.err)
            self.assertEqual(self.paths.count(actions.WORKFLOW + "/dispatches"), 1)

    def test_failed_write(self):
        for path in ("issues/1/comments", actions.WORKFLOW + "/dispatches"):
            self.assertEqual(
                self.invoke(
                    ["--yes"],
                    [OPEN] * 2,
                    failure=(path, common.RequestTimeout("timeout")),
                ),
                1,
            )
            self.assertEqual(self.paths[-1], path)
            self.assertEqual(self.paths.count(path), 1)
            self.assertNotIn("close", self.paths)
