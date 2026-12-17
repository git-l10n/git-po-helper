import io
import runpy
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import call, patch

from pr_tools import actions, restore
from pr_tools.common import Error

OPEN = {"state": "open", "merged": False, "base": {"ref": "master"}}


class TriggerTest(unittest.TestCase):
    def invoke(self, args, prs=(), snapshots=(), matches=(), recovery=None):
        script = Path(__file__).resolve().parent.parent / "pr-trigger.py"
        with (
            patch("pr_tools.common.repository", return_value="org/repo"),
            patch("pr_tools.common.api", side_effect=prs) as self.read,
            patch.object(actions, "snapshot", side_effect=snapshots) as self.snap,
            patch.object(
                restore, "close_and_reopen", return_value=OPEN, side_effect=recovery
            ) as self.write,
            patch.object(actions, "poll", side_effect=matches) as self.poll,
            patch("sys.argv", [str(script), *args]),
            patch("sys.stdout", new_callable=io.StringIO) as out,
            patch("sys.stderr", new_callable=io.StringIO) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(str(script), run_name="__main__")
        return result.exception.code, out.getvalue(), err.getvalue()

    def test_invalid_batch(self):
        for arg in ["0", "-1", "1_2", "x"]:
            self.assertEqual(self.invoke(["1", arg])[0], 2)
            self.read.assert_not_called()
            self.write.assert_not_called()

    def test_preflight(self):
        for pr in [
            {},
            OPEN | {"merged": True},
            OPEN | {"state": "closed"},
            OPEN | {"base": {"ref": "next"}},
            OPEN,
        ]:
            status, out, err = self.invoke(["1"], [pr], [Error("inactive")])
            self.assertEqual((status, out), (1, ""))
            self.assertIn("org/repo #1 preflight", err)
            self.assertEqual(self.snap.call_count, int(pr == OPEN))
            self.write.assert_not_called()

    def test_batch(self):
        snaps = [SimpleNamespace(master=m) for m in "AB"]
        for failure, code in [
            (Error("timeout"), 1),
            (KeyboardInterrupt(), 130),
            (RuntimeError("secret"), 1),
            (("indirect", "url2"), 0),
        ]:
            args = ["2", "02", "1"] + (["3"] if code else [])
            status, out, err = self.invoke(
                args, [OPEN, OPEN], snaps, [("direct", "url1"), failure]
            )
            self.assertEqual(status, code)
            self.assertEqual(
                out,
                "#2 master=A direct url1\n"
                + ("" if code else "#1 master=B indirect url2\n"),
            )
            self.assertNotIn("secret", err)
            if code:
                self.assertIn("org/repo #1 PR restored, run unconfirmed", err)
            self.assertEqual(
                self.read.call_args_list,
                [call("org/repo", f"pulls/{n}") for n in (2, 1)],
            )
            self.assertEqual(
                self.write.call_args_list, [call("org/repo", n) for n in (2, 1)]
            )
            self.assertEqual(self.poll.call_args_list, [call(s, OPEN) for s in snaps])

    def test_interrupted_cleanup(self):
        failure = restore.RecoveryError("org/repo #2 possibly still closed", True)
        status, out, err = self.invoke(["2", "1"], [OPEN], [None], recovery=failure)
        self.assertEqual((status, out), (130, ""))
        self.assertIn("possibly still closed", err)
        self.poll.assert_not_called()
        self.read.assert_called_once()
