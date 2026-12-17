import io
import runpy
import unittest
from pathlib import Path
from unittest.mock import call, patch

from pr_tools import actions, restore
from pr_tools.common import Error

REPO = "org/repo"
MASTER = "a" * 40
HEAD = "b" * 40
BASE = {"ref": "master", "sha": MASTER, "repo": {"full_name": REPO}}
SOURCE = {"ref": "topic", "sha": HEAD, "repo": {"full_name": "fork/repo"}}
OPEN = {
    "number": 1,
    "state": "open",
    "merged": False,
    "base": BASE,
    "head": SOURCE,
    "title": "Fix\n\x1btitle",
    "user": {"login": "a\u202eb"},
}
WORKFLOW = {"state": "active", "id": 7}
EXECUTE = ["--trigger", "--yes"]


def baseline(workflow=WORKFLOW, master=MASTER, runs=()):
    return [
        workflow,
        (
            {"workflow_runs": list(runs), "total_count": len(runs)},
            {"Date": "Wed, 16 Dec 2026 12:00:00 GMT"},
        ),
        {"object": {"sha": master}},
    ]


class TriggerTest(unittest.TestCase):
    def invoke(self, args, prs=(), snapshots=(), matches=(), recovery=None, answers=()):
        script = Path(__file__).resolve().parent.parent / "pr-trigger.py"
        with (
            patch("pr_tools.common.repository", return_value=REPO),
            patch("pr_tools.common.api", side_effect=prs) as self.read,
            patch.object(actions, "api", side_effect=snapshots) as self.requests,
            patch("pr_tools.confirm.confirm", side_effect=answers) as self.confirm,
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

    def test_preview_help(self):
        status, out, err = self.invoke(["--help"])
        self.assertEqual((status, err), (0, ""))
        for flag in ("--trigger", "--yes"):
            self.assertIn(flag, out)
        for flag in ("--check", "--no-check"):
            self.assertNotIn(flag, out)

    def test_invalid_batch(self):
        for args in [
            ["1", arg] for arg in ["0", "-1", "1_2", "x", "--yes", "--t", "--trig"]
        ] + [["--trigger", "--y", "1"], ["--t", "--yes", "1"]]:
            with self.subTest(args=args):
                status, out, err = self.invoke(args)
                self.assertEqual((status, out), (2, ""))
                self.assertIn("usage:", err)
                self.read.assert_not_called()
                self.requests.assert_not_called()
                self.confirm.assert_not_called()
                self.write.assert_not_called()

    def test_preview(self):
        status, out, err = self.invoke(
            ["2", "02", "1"], [OPEN | {"number": 2}, OPEN], baseline() * 2
        )
        self.assertEqual(status, 0)
        self.assertIn("--trigger", err)
        self.assertEqual(
            out,
            "".join(
                f"org/repo #{n} (open) Fix  title\n  Author: @a b\n  Target: master {MASTER}\n"
                f"  Source: fork/repo:topic {HEAD}\n  Action: close and reopen to trigger l10n.yml\n\n"
                for n in (2, 1)
            ),
        )
        self.assertEqual(self.read.call_count, 2)
        self.assertEqual(self.requests.call_count, 6)
        self.confirm.assert_not_called()
        self.write.assert_not_called()

    def test_preflight(self):
        for pr in [
            {},
            OPEN | {"merged": True},
            OPEN | {"state": "closed"},
            OPEN | {"base": BASE | {"ref": "next"}},
            OPEN,
        ]:
            status, out, err = self.invoke(EXECUTE + ["1"], [pr], [Error("inactive")])
            self.assertEqual((status, out), (1, ""))
            self.assertIn("org/repo #1 preflight", err)
            self.assertEqual(self.requests.call_count, int(pr == OPEN))
            self.write.assert_not_called()

    def test_confirmation_stops_batch(self):
        for answer, code in [(False, 1), (OSError(), 1), (KeyboardInterrupt(), 130)]:
            status, out, err = self.invoke(
                ["--trigger", "1", "2", "3"],
                [OPEN, OPEN, OPEN | {"number": 2}],
                baseline() * 3,
                [("direct", "url")],
                answers=[True, answer],
            )
            self.assertEqual((status, out), (code, f"#1 master={MASTER} direct url\n"))
            self.assertIn("org/repo #2 confirmation", err)
            self.assertEqual(self.confirm.call_count, 2)
            self.assertIn("org/repo #2", self.confirm.call_args.args[0])
            self.assertIn("Close and reopen", self.confirm.call_args.args[1])
            self.write.assert_called_once_with(REPO, 1)
            self.assertEqual(self.read.call_count, 3)

    def test_revalidate(self):
        other = "c" * 40
        for pr, requests in [
            (OPEN | {"state": "closed"}, []),
            (OPEN | {"merged": True}, []),
            (OPEN | {"merged_at": "now"}, []),
            (OPEN | {"number": 2}, []),
            (OPEN | {"base": BASE | {"repo": {"full_name": "other/repo"}}}, []),
            (OPEN | {"base": BASE | {"ref": "next"}}, []),
            (OPEN | {"base": BASE | {"sha": other}}, baseline()),
            (OPEN | {"base": BASE | {"sha": other}}, baseline(master=other)),
            (OPEN, baseline(master=other)),
            (OPEN, baseline(workflow={"state": "disabled"})),
            (OPEN, baseline(workflow=WORKFLOW | {"id": 8})),
            (OPEN | {"head": SOURCE | {"sha": other}}, baseline()),
            (OPEN | {"head": SOURCE | {"ref": "next"}}, baseline()),
            (
                OPEN | {"head": SOURCE | {"repo": {"full_name": "other/repo"}}},
                baseline(),
            ),
            (Error("timeout"), []),
            (OPEN, [Error("timeout")]),
        ]:
            with self.subTest(pr=pr, requests=requests):
                status, out, err = self.invoke(
                    ["--trigger", "1", "2"],
                    [OPEN, pr],
                    baseline() + requests,
                    answers=[True],
                )
                self.assertEqual((status, out), (1, ""))
                self.assertIn("org/repo #1 revalidation", err)
                self.assertNotIn("unexpected failure", err)
                self.confirm.assert_called_once()
                self.write.assert_not_called()
                self.assertEqual(self.read.call_args_list, [call(REPO, "pulls/1")] * 2)

    def test_new_run_during_confirmation_is_in_verification_baseline(self):
        refreshed = baseline(runs=[{"id": 123, "run_number": 42}])
        status, out, err = self.invoke(
            ["--trigger", "1"],
            [OPEN, OPEN],
            baseline() + refreshed,
            [("direct", "url")],
            answers=[True],
        )
        self.assertEqual(
            (status, out, err), (0, f"#1 master={MASTER} direct url\n", "")
        )
        self.write.assert_called_once_with(REPO, 1)
        self.poll.assert_called_once()
        self.assertEqual(self.poll.call_args.args[0].ids, {123})

    def test_batch(self):
        for failure, code in [
            (Error("timeout"), 1),
            (KeyboardInterrupt(), 130),
            (RuntimeError("secret"), 1),
            (("indirect", "url2"), 0),
        ]:
            args = ["2", "02", "1"] + (["3"] if code else [])
            status, out, err = self.invoke(
                EXECUTE + args,
                [OPEN | {"number": 2}, OPEN],
                baseline() * 2,
                [("direct", "url1"), failure],
            )
            self.assertEqual(status, code)
            self.assertEqual(
                out,
                f"#2 master={MASTER} direct url1\n"
                + ("" if code else f"#1 master={MASTER} indirect url2\n"),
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
            self.assertEqual(
                [c.args[0].number for c in self.poll.call_args_list], [2, 1]
            )
            self.confirm.assert_not_called()

    def test_interrupted_cleanup(self):
        failure = restore.RecoveryError("org/repo #2 possibly still closed", True)
        status, out, err = self.invoke(
            EXECUTE + ["2", "1"], [OPEN | {"number": 2}], baseline(), recovery=failure
        )
        self.assertEqual((status, out), (130, ""))
        self.assertIn("possibly still closed", err)
        self.poll.assert_not_called()
        self.read.assert_called_once()
