import io
import runpy
import signal
import sys
import unittest
from threading import Barrier
from unittest.mock import Mock, call, patch

from pr_tools import actions, common
from pr_tools.restore import Error, RecoveryError, close_and_reopen

OPEN = {"state": "open"}
CLOSED = {"state": "closed"}
MERGED = dict(CLOSED, merged=True)


class RecoveryTest(unittest.TestCase):
    def exercise(self, events, sequence, code=0, diagnostic=""):
        previous = signal.getsignal(signal.SIGINT)
        with (
            patch("pr_tools.restore.api", side_effect=events) as api,
            patch("pr_tools.restore.time.sleep") as sleep,
        ):
            if code:
                with self.assertRaisesRegex(RecoveryError, diagnostic) as caught:
                    close_and_reopen("a/b", 7)
                self.assertEqual(caught.exception.exit_code, code)
                self.assertNotIn("secret", str(caught.exception))
            else:
                self.assertEqual(close_and_reopen("a/b", 7), OPEN)
        self.assertIs(signal.getsignal(signal.SIGINT), previous)
        self.assertEqual(
            [c.kwargs.get("data", {}).get("state", "get") for c in api.call_args_list],
            sequence.split(),
        )
        self.assertEqual(
            sleep.call_args_list,
            [call(t) for t in (1, 2, 4)[: max(0, sequence.count("open") - 1)]],
        )

    def test_readback(self):
        for response in (OPEN, Error("timeout")):
            self.exercise([CLOSED, response, OPEN], "closed open get")
        self.exercise(
            [CLOSED] + [OPEN, CLOSED] * 3 + [OPEN, OPEN], "closed" + " open get" * 4
        )
        self.exercise([CLOSED, OPEN, MERGED], "closed open get", 1, "merged")
        self.exercise(
            [CLOSED, MERGED, Error("timeout")], "closed open get", 1, "merged"
        )

    def test_close_failure(self):
        self.exercise([Error("denied", 403)], "closed", 1, "denied")
        self.exercise([Error("timeout"), OPEN], "closed get", 1, "timeout")
        self.exercise(
            [RuntimeError("secret"), CLOSED, OPEN, OPEN],
            "closed get open get",
            1,
            "exception",
        )
        self.exercise(
            [KeyboardInterrupt(), Error("timeout"), OPEN, OPEN],
            "closed get open get",
            130,
        )

    def test_budget(self):
        for failure, code, reason in (
            (CLOSED, 1, "closed"),
            (Error("timeout secret"), 1, "request failed"),
            (None, 1, "invalid response"),
            (KeyboardInterrupt(), 130, "interrupted"),
        ):
            self.exercise(
                [CLOSED] + [OPEN, failure] * 4,
                "closed" + " open get" * 4,
                code,
                f"(?s)(?=.*{reason})(?=.*gh pr reopen 7 --repo a/b)",
            )
        self.exercise([CLOSED, KeyboardInterrupt(), OPEN], "closed open get", 130)
        self.exercise([CLOSED, RuntimeError("secret"), OPEN], "closed open get", 1)

    def test_reopen_progress(self):
        for broken in (False, True):
            progress = Mock(side_effect=BrokenPipeError if broken else None)
            with (
                patch(
                    "pr_tools.restore.api",
                    side_effect=[CLOSED, OPEN, CLOSED, OPEN, OPEN],
                ),
                patch("pr_tools.restore.time.sleep"),
            ):
                self.assertEqual(close_and_reopen("a/b", 7, progress), OPEN)
            self.assertEqual(
                progress.call_args_list,
                [call(7, 0, False), call(7, 1, False)][: 1 if broken else 2],
            )

    def test_deferred_interrupts(self):
        replies = iter([CLOSED, OPEN, OPEN])

        def interrupt(*args, **kwargs):
            signal.raise_signal(signal.SIGINT)
            return next(replies)

        self.exercise(interrupt, "closed open get", 130, "interrupted")

    def test_post_reopen_failures(self):
        master = "a" * 40
        pr = dict(
            OPEN,
            number=7,
            merged=False,
            base=dict(
                ref="master",
                sha=master,
                repo=dict(full_name="a/b", default_branch="l10n"),
            ),
            head=dict(repo=dict(full_name="a/c"), sha="b" * 40, ref="topic"),
        )
        ref = {"object": {"sha": master}}
        script = str(common.SCRIPTS_DIR / "pr-trigger.py")
        for fail_master in (True, False):
            for failure in (
                Error("denied", 403),
                Error("limited", 429),
                common.RequestTimeout("timeout"),
                KeyboardInterrupt(),
            ):
                with self.subTest(master=fail_master, failure=failure):
                    self.exercise_round(fail_master, failure, pr, ref, script)

    def exercise_round(self, fail_master, failure, pr, ref, script):
        ready = Barrier(2, timeout=3)
        writes = []
        reads = []

        def restore(repo, path, data=None, **kwargs):
            self.assertEqual(path, "pulls/7")
            if data:
                writes.append(data["state"])
                return data
            return pr

        def read(repo, path, **kwargs):
            if not writes:
                return {
                    "pulls/7": pr,
                    actions.WORKFLOW: dict(id=1, state="active"),
                    actions.LATEST: (
                        dict(total_count=0, workflow_runs=[]),
                        {"Date": "Wed, 16 Dec 2026 00:00:00 GMT"},
                    ),
                    "git/ref/heads/master": ref,
                }[path]
            reads.append(path)
            ready.wait()
            if path.startswith("git/") == fail_master:
                raise failure
            if not fail_master:
                return ref
            return dict(
                total_count=101, workflow_runs=[dict(id=i + 1) for i in range(100)]
            )

        with (
            patch.object(common, "repository", return_value="a/b"),
            patch("subprocess.run", side_effect=AssertionError("unexpected gh call")),
            patch("pr_tools.restore.api", side_effect=restore),
            patch.object(actions, "api", side_effect=read),
            patch.object(
                sys,
                "argv",
                [
                    script,
                    "--trigger",
                    "--yes",
                    "--no-check",
                    "--use-close-reopen",
                    "--no-comment",
                    "7",
                    "8",
                ],
            ),
            patch.object(sys, "stdout", io.StringIO()) as out,
            patch.object(sys, "stderr", io.StringIO()) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(script, run_name="__main__")
        self.assertEqual(
            result.exception.code, 130 if isinstance(failure, KeyboardInterrupt) else 1
        )
        self.assertIn("PR restored, run unconfirmed", err.getvalue())
        self.assertNotIn("https://", out.getvalue() + err.getvalue())
        self.assertEqual(writes, ["closed", "open"])
        self.assertEqual(len(reads), 2)

    def test_sigint_after_restore(self):
        snap = Mock()
        snap.since.isoformat.return_value = "2026-12-16T00:00:00Z"
        with (
            patch.object(actions, "api", return_value={}),
            patch.object(
                actions,
                "wait",
                side_effect=lambda tasks: signal.raise_signal(signal.SIGINT),
            ),
            self.assertRaises(KeyboardInterrupt),
        ):
            actions.poll(snap, OPEN)
