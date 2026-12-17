import signal
import unittest
from unittest.mock import Mock, call, patch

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
