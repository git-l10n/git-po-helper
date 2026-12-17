import io
import os
import runpy
import unittest
from pathlib import Path
from threading import Barrier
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


SUCCESS = dict(
    id=123,
    created_at="2026-12-16T11:56:00Z",
    run_number=42,
    run_attempt=1,
    repository={"full_name": REPO},
    workflow_id=7,
    event="pull_request_target",
    head_repository=SOURCE["repo"],
    head_branch="topic",
    head_sha=HEAD,
    pull_requests=[OPEN],
    status="completed",
    conclusion="success",
    html_url=f"https://github.com/{REPO}/actions/runs/123",
)


def baseline(workflow=WORKFLOW, master=MASTER, runs=()):
    return [
        workflow,
        (
            {"workflow_runs": list(runs), "total_count": len(runs)},
            {"Date": "Wed, 16 Dec 2026 12:00:00 GMT"},
        ),
        {"object": {"sha": master}},
    ]


def forced_requests(responses):
    # Concurrent requests can arrive in any order.
    endpoints = [actions.WORKFLOW, actions.LATEST, "git/ref/heads/master"]
    replies = dict(zip(endpoints, responses, strict=True))

    def get(repo, endpoint, **kwargs):
        value = replies[endpoint]
        if isinstance(value, Exception):
            raise value
        return value

    return get


class Terminal(io.StringIO):
    def isatty(self):
        return True


class TriggerTest(unittest.TestCase):
    def invoke(
        self,
        args,
        prs=(),
        snapshots=(),
        matches=(),
        recovery=None,
        answers=(),
        tty=False,
    ):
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
            patch("sys.stdout", new_callable=Terminal if tty else io.StringIO) as out,
            patch("sys.stderr", new_callable=Terminal if tty else io.StringIO) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(str(script), run_name="__main__")
        return result.exception.code, out.getvalue(), err.getvalue()

    def test_terminal_output(self):
        def reopen(repo, number, progress):
            progress(number, 0, False)
            progress(number, 1, False)
            return OPEN

        with patch.dict(os.environ, {"NO_COLOR": "1"}):
            status, out, err = self.invoke(
                ["--trigger", "1", "2", "3", "4"],
                [OPEN, OPEN, OPEN | {"number": 2}, Error("timeout")],
                baseline() * 2 + baseline(runs=[SUCCESS | {"pull_requests": []}]),
                [("indirect", SUCCESS["html_url"])],
                reopen,
                [True],
                tty=True,
            )
        self.assertEqual(status, 1)
        self.assertIn("[SUCCESS] GitHub Actions triggered", out)
        self.assertIn("INDIRECT", out)
        self.assertIn(MASTER[:12], out)
        self.assertNotIn(MASTER, out)
        self.assertIn(SUCCESS["html_url"], out)
        self.assertNotIn("\x1b", out + err)
        for step in range(1, 5):
            self.assertIn(f"[{step}/4]", err)
        for token in ("Retrying (1/3)", "FAILED", "[SKIPPED]", "[ERROR]", "Summary"):
            self.assertIn(token, err)
        for key in ("Triggered", "Skipped", "Failed", "Not attempted"):
            self.assertRegex(err, key + r"\s*: 1")
        self.confirm.assert_called_once()

    def test_terminal_trigger_flags(self):
        def reopen(repo, number, progress):
            progress(number, 0, False)
            return OPEN

        for flags in (["--yes"], ["--no-check"], ["--no-check", "--yes"]):
            with self.subTest(flags=flags):
                count = 1 if "--yes" in flags else 2
                status, out, err = self.invoke(
                    ["--trigger", *flags, "1"],
                    [OPEN] * count,
                    forced_requests(baseline())
                    if "--no-check" in flags
                    else baseline() * count,
                    [("indirect", SUCCESS["html_url"])],
                    reopen,
                    [True],
                    tty=True,
                )
                self.assertEqual(status, 0)
                self.assertEqual(self.confirm.call_count, count - 1)
                self.assertEqual(self.read.call_count, count)
                for flag in ("--yes", "--no-check"):
                    self.assertEqual(f"Skipped ({flag})" in err, flag in flags)
                for step in range(1, 5):
                    self.assertEqual(err.count(f"[{step}/4]"), 1)
                self.assertIn("[SUCCESS]", out)
                self.assertIn("INDIRECT", out)
                self.assertIn(SUCCESS["html_url"], out)
                self.assertNotIn(MASTER, out)

    def test_quiet(self):
        for flag in ("-q", "--quiet"):
            status, out, err = self.invoke(
                ["--trigger", flag, "1"],
                [OPEN, OPEN],
                baseline() * 2,
                [("direct", SUCCESS["html_url"])],
                answers=[True],
                tty=True,
            )
            self.assertEqual((status, out, err), (0, SUCCESS["html_url"] + "\n", ""))
            self.confirm.assert_called_once()
        self.assertEqual(
            self.invoke(
                [*EXECUTE, "-q", "1"], [OPEN], baseline(runs=[SUCCESS]), tty=True
            ),
            (0, "", ""),
        )
        self.write.assert_not_called()
        status, out, err = self.invoke(
            [*EXECUTE, "-q", "1"], [Error("timeout")], tty=True
        )
        self.assertEqual((status, out), (1, ""))
        self.assertIn("timeout", err)

    def test_terminal_check(self):
        with patch.dict(os.environ, {}, clear=True):
            status, out, err = self.invoke(
                ["--check", "1"], [OPEN], baseline(runs=[SUCCESS]), tty=True
            )
            self.assertEqual(status, 3)
            self.assertIn("Reading PR #1", err)
            self.assertIn("[RECENT] Skip", out)
            self.assertIn("l10n.yml #42", out)
            _, _, err = self.invoke(
                ["--trigger", "1"], [OPEN], baseline(runs=[SUCCESS]), tty=True
            )
            self.assertIn("\x1b[1;33m[SKIPPED]", err)

    def test_preview_help(self):
        status, out, err = self.invoke(["--help"])
        self.assertEqual((status, err), (0, ""))
        for flag in ("--trigger", "--yes", "--check", "--no-check"):
            self.assertIn(flag, out)
        self.assertIn("UNKNOWN", out)

    def test_invalid_batch(self):
        for args in [
            ["1", arg] for arg in ["0", "-1", "1_2", "x", "--yes", "--t", "--trig"]
        ] + [
            ["--trigger", "--y", "1"],
            ["--t", "--yes", "1"],
            ["--ch", "1"],
            ["--no", "1"],
            ["--t", "--n", "--y", "979"],
            ["--trigger", "--no-ch", "1"],
            ["--trigger", "--ch", "1"],
            ["--no-check", "1"],
            ["--check", "--yes", "1"],
            ["--trigger", "--check", "--no-check", "1"],
        ]:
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
        self.assertIn("--trigger [--no-check]", err)
        self.assertEqual(
            out,
            "".join(
                f"org/repo #{n} (open) Fix  title\n  Author: @a b\n  Target: master {MASTER}\n"
                f"  Source: fork/repo:topic {HEAD}\n  Action: close and reopen to trigger l10n.yml\n\n"
                for n in (2, 1)
            ),
        )
        self.assertEqual(self.read.call_count, 2)
        self.requests.assert_not_called()
        self.confirm.assert_not_called()
        self.write.assert_not_called()

    def test_preflight(self):
        for pr, reason in [
            ({}, "could not verify the PR number and repository"),
            (OPEN | {"state": "closed", "merged": True}, "already been merged"),
            (OPEN | {"state": "closed"}, "closed and unmerged"),
            (OPEN | {"merged": None}, "could not verify the PR state"),
            (
                OPEN | {"base": BASE | {"ref": "next"}},
                "does not target the master branch",
            ),
            (OPEN, "inactive"),
        ]:
            status, out, err = self.invoke(
                ["--trigger", "1"], [pr], [Error("inactive")]
            )
            self.assertEqual((status, out), (1, ""))
            self.assertIn("org/repo #1 build not triggered:", err)
            self.assertIn(reason, err)
            self.assertEqual(self.requests.call_count, int(pr == OPEN))
            self.confirm.assert_not_called()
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

    def test_check_batch(self):
        second = OPEN | {"number": 2}
        for pr, runs, code in [
            (second, [SUCCESS | {"pull_requests": [second]}], 3),
            (second, [], 0),
            (Error("timeout"), [], 1),
            (KeyboardInterrupt(), [], 130),
        ]:
            status, out, err = self.invoke(
                ["--check", "1", "2"],
                [OPEN, pr],
                baseline(runs=[SUCCESS]) + baseline(runs=runs),
            )
            self.assertEqual(status, code)
            self.assertIn("Result: RECENT", out)
            if code == 0:
                self.assertIn("Result: NOT-FOUND", out)
            if code in (0, 3):
                self.assertEqual(err, "")
                self.assertEqual(out.count("PR: "), 2)
            self.confirm.assert_not_called()
            self.write.assert_not_called()

    def test_recent_source_match(self):
        recent = SUCCESS | {"pull_requests": []}
        for args in (["--check"], ["--trigger"], EXECUTE):
            status, out, err = self.invoke(
                args + ["1"], [OPEN], baseline(runs=[recent])
            )
            self.assertEqual(status, 3 if args == ["--check"] else 0)
            self.assertIn("source + time (base unverified)", out + err)
            self.assertIn("4m 00s ago", out + err)
            self.assertNotIn("warning", err)
            self.confirm.assert_not_called()
            self.write.assert_not_called()
        for changes in (
            {"conclusion": "failure"},
            {"conclusion": "cancelled"},
            {"created_at": "2026-12-16T11:49:59Z"},
        ):
            status, _, err = self.invoke(
                ["--trigger", "1"],
                [OPEN],
                baseline(runs=[recent | changes]),
                answers=[False],
            )
            self.assertEqual(status, 1)
            self.assertNotIn("warning", err)
            self.confirm.assert_called_once()
            self.write.assert_not_called()

    def test_unverified_success(self):
        for args in [["--check"], EXECUTE]:
            status, out, err = self.invoke(
                args + ["1"],
                [OPEN],
                baseline(runs=[SUCCESS | {"created_at": None}]),
                [("direct", "url")],
            )
            self.assertEqual(status, 0)
            self.assertIn("#1 UNKNOWN", err)
            self.assertIn("duplicate", err)
            self.confirm.assert_not_called()
            if args == EXECUTE:
                self.write.assert_called_once_with(REPO, 1)
                self.assertIn("direct url", out)
            else:
                self.assertIn("Result: UNKNOWN", out)
                self.write.assert_not_called()

    def test_skip_before_confirmation(self):
        second = OPEN | {"number": 2}
        for flags in [[], ["--check"]]:
            with self.subTest(flags=flags):
                status, out, err = self.invoke(
                    ["--trigger", *flags, "1", "2"],
                    [OPEN, second, second],
                    baseline(runs=[SUCCESS]) + baseline() * 2,
                    [("direct", "url")],
                    answers=[True],
                )
                self.assertEqual((status, out), (0, f"#2 master={MASTER} direct url\n"))
                self.assertIn("#1 skipped: recent build succeeded", err)
                self.assertEqual(
                    self.read.call_args_list,
                    [call(REPO, f"pulls/{n}") for n in (1, 2, 2)],
                )
                self.confirm.assert_called_once()
                self.assertIn("org/repo #2", self.confirm.call_args.args[0])
                self.write.assert_called_once_with(REPO, 2)

    def test_skip_and_continue(self):
        for flags in [[], ["--check"]]:
            for initial in [True, False]:
                args = EXECUTE if initial else ["--trigger"]
                second = OPEN | {"number": 2}
                status, out, err = self.invoke(
                    args + flags + ["1", "2"],
                    [OPEN, second] if initial else [OPEN, OPEN, second, second],
                    ([] if initial else baseline())
                    + baseline(runs=[SUCCESS])
                    + baseline() * (1 if initial else 2),
                    [("direct", "url")],
                    answers=[True, True],
                )
                self.assertEqual((status, out), (0, f"#2 master={MASTER} direct url\n"))
                self.assertIn("#1 skipped: recent build succeeded", err)
                self.assertIn(SUCCESS["html_url"], err)
                self.assertEqual(self.confirm.call_count, 0 if initial else 2)
                self.write.assert_called_once_with(REPO, 2)

    def test_force(self):
        for flags, code in [([], 1), (["--yes"], 0)]:
            status, out, err = self.invoke(
                ["--trigger", "--no-check", *flags, "1"],
                [OPEN],
                forced_requests(baseline(runs=[SUCCESS])),
                [("direct", "url")],
                answers=[False],
            )
            self.assertEqual(status, code)
            self.assertNotIn("UNKNOWN", err)
            self.assertEqual(self.requests.call_count, 3 if flags else 0)
            if flags:
                self.confirm.assert_not_called()
                self.write.assert_called_once_with(REPO, 1)
                self.poll.assert_called_once()
            else:
                self.confirm.assert_called_once()
                self.write.assert_not_called()

    def test_forced_parallel_reads(self):
        ready = Barrier(4, timeout=3)
        get = forced_requests(baseline())

        def fetch_pr(*args):
            ready.wait()
            return OPEN

        def fetch_snapshot(*args, **kwargs):
            ready.wait()
            return get(*args, **kwargs)

        status, _, err = self.invoke(
            [*EXECUTE, "--no-check", "1"], fetch_pr, fetch_snapshot, [("direct", "url")]
        )
        self.assertEqual((status, err), (0, ""))
        self.read.assert_called_once_with(REPO, "pulls/1")
        self.assertEqual(self.requests.call_count, 3)
        self.assertEqual(self.poll.call_args.args[0].latest, 0)

    def test_forced_confirmation(self):
        replies = baseline(runs=[SUCCESS])
        replies[1][0]["total_count"] = 200
        status, _, err = self.invoke(
            ["--trigger", "--no-check", "1"],
            [OPEN, OPEN],
            forced_requests(replies),
            [("direct", "url")],
            answers=[True],
        )
        self.assertEqual((status, err), (0, ""))
        self.assertEqual(self.read.call_args_list, [call(REPO, "pulls/1")] * 2)
        self.assertCountEqual(
            [c.args[1] for c in self.requests.call_args_list],
            [
                actions.WORKFLOW,
                "actions/workflows/l10n.yml/runs?event=pull_request_target&per_page=1",
                "git/ref/heads/master",
            ],
        )
        snap = self.poll.call_args.args[0]
        self.assertEqual((snap.ids, snap.latest), ({123}, 42))
        self.assertIsNone(snap.match([SUCCESS]))

    def test_forced_revalidate(self):
        other = "c" * 40
        for pr, replies in [
            (OPEN | {"state": "closed"}, baseline()),
            (OPEN | {"head": SOURCE | {"sha": other}}, baseline()),
            (OPEN | {"base": BASE | {"sha": other}}, baseline(master=other)),
            (OPEN, baseline(master=other)),
            (OPEN, baseline(workflow={"state": "disabled"})),
            (OPEN, baseline(runs=[SUCCESS | {"workflow_id": 8}])),
            (OPEN, baseline(runs=[SUCCESS, SUCCESS])),
            (OPEN, [WORKFLOW, Error("timeout"), {"object": {"sha": MASTER}}]),
        ]:
            with self.subTest(pr=pr, replies=replies):
                code, _, err = self.invoke(
                    ["--trigger", "--no-check", "1"],
                    [OPEN, pr],
                    forced_requests(replies),
                    answers=[True],
                )
                self.assertEqual(code, 1)
                self.assertIn("revalidation", err)
                self.assertNotIn("unexpected failure", err)
                self.confirm.assert_called_once()
                self.write.assert_not_called()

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
            if len(requests) == 3:
                requests[1][0].update(
                    workflow_runs=[
                        SUCCESS
                        | {
                            "workflow_id": requests[0].get("id", 7),
                            "pull_requests": [pr],
                            "head_sha": pr["head"]["sha"],
                            "head_branch": pr["head"]["ref"],
                            "head_repository": pr["head"]["repo"],
                        }
                    ],
                    total_count=1,
                )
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
        refreshed = baseline(runs=[SUCCESS | {"pull_requests": [OPEN | {"number": 2}]}])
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
