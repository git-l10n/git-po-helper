import io
import os
import runpy
import sys
import unittest
from datetime import datetime
from pathlib import Path
from threading import Barrier, Condition, current_thread
from unittest.mock import Mock, call, patch

from pr_tools import actions, restore
from pr_tools.common import Error

REPO = "org/repo"
MASTER = "a" * 40
HEAD = "b" * 40
BASE = {
    "ref": "master",
    "sha": MASTER,
    "repo": {"full_name": REPO, "default_branch": "l10n"},
}
SOURCE = {"ref": "topic", "sha": HEAD, "repo": {"full_name": "fork/repo"}}
OPEN = {
    "labels": [],
    "number": 1,
    "state": "open",
    "merged": False,
    "base": BASE,
    "head": SOURCE,
    "title": "Fix\n\x1btitle",
    "user": {"login": "a\u202eb"},
}
WORKFLOW = {"state": "active", "id": 7}
NOW = datetime.fromisoformat("2026-12-16T12:00:00.999Z")
FILTERED = actions.RUNS + "&created=%3E%3D2026-12-16T11%3A49%3A00Z"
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


def requests_by_endpoint(responses, forced=False):
    # Concurrent requests can arrive in any order.
    endpoints = [
        actions.WORKFLOW,
        actions.LATEST if forced else actions.RUNS,
        "git/ref/heads/master",
    ]
    replies = {endpoint: iter(responses[i::3]) for i, endpoint in enumerate(endpoints)}

    def get(repo, endpoint, **kwargs):
        if endpoint == actions.LATEST and not forced:
            return baseline()[1]
        if endpoint.startswith(actions.RUNS + "&created="):
            endpoint = actions.RUNS
        value = next(replies[endpoint])
        if isinstance(value, Exception):
            raise value
        return value

    return get


def empty_history(latest, fallback):
    pages = {
        FILTERED: baseline()[1],
        actions.LATEST: baseline(runs=latest)[1],
        actions.WORKFLOW: WORKFLOW,
        "git/ref/heads/master": baseline()[2],
    }
    if fallback is not None:
        pages[actions.RUNS] = baseline(runs=fallback)[1]
    return lambda repo, endpoint, **kwargs: pages[endpoint]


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
        if "--trigger" in args:
            args = [*args, "--use-close-reopen", "--no-comment"]
        self.read = Mock(side_effect=prs)
        if not callable(snapshots):
            snapshots = requests_by_endpoint(snapshots, "--no-check" in args)
        self.requests = Mock(side_effect=snapshots)
        self.master = Mock(return_value=baseline()[2])

        def fetch(repo, endpoint, **kwargs):
            if endpoint == "git/ref/heads/master" and "--trigger" not in args:
                return self.master(repo, endpoint, **kwargs)
            handler = self.read if endpoint.startswith("pulls/") else self.requests
            return handler(repo, endpoint, **kwargs)

        script = Path(__file__).resolve().parent.parent / "pr-trigger.py"
        with (
            patch("pr_tools.common.repository", return_value=REPO),
            patch("subprocess.run", side_effect=AssertionError("unexpected gh call")),
            patch("pr_tools.common.api", self.read),
            patch.object(actions, "api", fetch),
            patch("pr_tools.runs.job_evidence", return_value=True),
            patch.object(actions, "_utcnow", return_value=NOW),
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

    def test_preview_normalizes_duplicates_without_writes(self):
        status, out, _ = self.invoke(
            ["01", "1"], [dict(OPEN, base=dict(BASE, sha="c" * 40))], baseline()
        )
        self.assertEqual(status, 0)
        self.assertIn("#1", out)
        self.assertIn("Target: master " + MASTER, out)
        self.master.assert_called_once()
        self.read.assert_called_once_with(REPO, "pulls/1")
        self.assertEqual(self.requests.call_count, 2)
        self.confirm.assert_not_called()
        self.write.assert_not_called()
        self.poll.assert_not_called()

    def test_terminal_output(self):
        def reopen(repo, number, progress):
            progress(number, 0, False)
            progress(number, 1, False)
            return OPEN

        with patch.dict(os.environ, {"NO_COLOR": "1"}):
            status, out, err = self.invoke(
                ["--trigger", "1", "2", "3", "4"],
                [OPEN, OPEN, OPEN | {"number": 2}, Error("timeout")],
                baseline() * 2
                + baseline(runs=[SUCCESS | {"pull_requests": []}])
                + baseline(),
                [("indirect", SUCCESS["html_url"])],
                reopen,
                [True],
                tty=True,
            )
        self.assertEqual(status, 1)
        self.assertIn("[SUCCESS] Workflow run located", out)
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

        for flags in (
            [],
            ["--check"],
            ["--yes"],
            ["--check", "--yes"],
            ["--no-check"],
            ["--no-check", "--yes"],
        ):
            with self.subTest(flags=flags):
                count = 1 if "--yes" in flags else 2
                status, out, err = self.invoke(
                    ["--trigger", *flags, "1"],
                    [OPEN] * count,
                    baseline() * count,
                    [("indirect", SUCCESS["html_url"])],
                    reopen,
                    [True],
                    tty=True,
                )
                self.assertEqual(status, 0)
                self.assertEqual(self.confirm.call_count, count - 1)
                self.assertEqual(self.read.call_count, count)
                history = "Skipped (--no-check)" if "--no-check" in flags else "Enabled"
                confirmation = "Skipped (--yes)" if "--yes" in flags else "Required"
                self.assertTrue(
                    err.startswith(
                        "\nTriggering checks for org/repo #1\n"
                        f"  History check: {history}\n"
                        f"  Confirmation : {confirmation}\n"
                    ),
                    err,
                )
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
            [*EXECUTE, "-q", "1"], [Error("timeout")], baseline(), tty=True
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
        for flag in ("--trigger", "--yes", "--check", "--no-check", "--max-age"):
            self.assertIn(flag, out)
        self.assertIn("UNKNOWN", out)
        help_text = " ".join(out.split())
        self.assertIn("upstream Git adds new strings for translation", help_text)
        self.assertIn("run CI and refresh the build notification", help_text)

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
            ["--max-age", "0", "1"],
            ["--trigger", "--no-check", "--max-age", "bad", "1"],
            ["--check", "1", "--max-age"],
            *[
                ["--trigger", "--max-age", value, "1"]
                for value in (
                    "-1",
                    "1.5h",
                    "1H",
                    "1h30m",
                    "1 h",
                    "5ms",
                    "s",
                    "",
                    " 1",
                    "1\n",
                    "１",
                )
            ],
            ["--check", "--yes", "1"],
            ["--check", "--no-comment", "1"],
            ["--check", "--use-close-reopen", "1"],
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

    def test_unprintable_duration(self):
        previous = sys.get_int_max_str_digits()
        self.addCleanup(sys.set_int_max_str_digits, previous)
        sys.set_int_max_str_digits(640)
        for value in ("9" * 641 + "s", "9" * 640 + "d"):
            status, out, err = self.invoke(["--trigger", "--max-age", value, "1"])
            self.assertEqual((status, out), (2, ""))
            self.assertIn("duration too large", err)
            self.assertNotIn("Traceback", err)
            self.assertNotIn(value, err)
            self.read.assert_not_called()
            self.requests.assert_not_called()
            self.confirm.assert_not_called()
            self.write.assert_not_called()

    def test_age_units(self):
        for value, limit in [
            (None, "10 minutes"),
            ("10", "10 minutes"),
            ("10m", "10 minutes"),
            ("600s", "10 minutes"),
            ("1", "60 seconds"),
            ("30s", "30 seconds"),
            ("2h", "7200 seconds"),
            ("1d", "86400 seconds"),
            ("999999999d", "86399999913600 seconds"),
        ]:
            with self.subTest(value=value):
                args = [] if value is None else ["--max-age", value]
                row = SUCCESS | {
                    "created_at": "2000-01-01T00:00:00Z"
                    if value == "999999999d"
                    else "2026-12-16T11:59:30Z"
                }
                status, out, err = self.invoke(
                    ["--check", *args, "1"], [OPEN], baseline(runs=[row])
                )
                self.assertEqual((status, err), (3, ""))
                self.assertIn("Result: RECENT", out)
                self.assertIn("within " + limit, out)
                self.assertEqual(self.requests.call_count, 2)
                self.confirm.assert_not_called()
                self.write.assert_not_called()

    def history_calls(self):
        return [
            c.args[1]
            for c in self.requests.call_args_list
            if c.args[1].startswith(actions.RUNS_PATH)
        ]

    def test_filter_duration(self):
        for value, endpoint in [
            ("1h", actions.RUNS + "&created=%3E%3D2026-12-16T10%3A59%3A00Z"),
            ("60m", actions.RUNS + "&created=%3E%3D2026-12-16T10%3A59%3A00Z"),
            ("999999999d", actions.RUNS),
        ]:
            row = (
                SUCCESS
                if value != "999999999d"
                else dict(SUCCESS, created_at="2000-01-01T00:00:00Z")
            )
            status, _, err = self.invoke(
                [*EXECUTE, "--max-age", value, "1"], [OPEN], baseline(runs=[row])
            )
            self.assertEqual(status, 0, err)
            self.assertIn("recent build succeeded", err)
            self.assertEqual(self.history_calls(), [endpoint])
            self.write.assert_not_called()
        status, out, _ = self.invoke(
            ["--check", "--max-age", "30s", "1"], [OPEN], baseline(runs=[SUCCESS])
        )
        self.assertEqual(status, 0)
        self.assertIn("EXPIRED", out)
        self.assertEqual(
            self.history_calls(),
            [actions.RUNS + "&created=%3E%3D2026-12-16T11%3A58%3A30Z"],
        )

    def test_unlimited_history(self):
        for value in ("0", "0s", "0m", "0h", "0d"):
            for flags in (["--check"], ["--trigger"], [*EXECUTE, "--check"]):
                with self.subTest(value=value, flags=flags):
                    old = SUCCESS | {"created_at": "2000-01-01T00:00:00Z"}
                    status, out, err = self.invoke(
                        [*flags, "--max-age", value, "1"], [OPEN], baseline(runs=[old])
                    )
                    self.assertEqual(status, 3 if flags == ["--check"] else 0)
                    if out:
                        self.assertIn("Result: SUCCESS", out)
                    self.assertIn("no age limit", out + err)
                    self.assertEqual(self.history_calls(), [actions.RUNS])
                    self.assertEqual(
                        self.requests.call_count, 3 if "--yes" in flags else 2
                    )
                    self.confirm.assert_not_called()
                    self.write.assert_not_called()

    def test_age_at_revalidation(self):
        current = SUCCESS | {"created_at": "2026-12-16T11:59:30Z"}
        status, out, err = self.invoke(
            ["--trigger", "--max-age", "30s", "1"],
            [OPEN, OPEN],
            baseline(runs=[SUCCESS]) + baseline(runs=[current]),
            answers=[True],
        )
        self.assertEqual((status, out), (0, ""))
        self.assertIn("within 30 seconds", err)
        self.assertEqual(
            self.history_calls(),
            [actions.RUNS + "&created=%3E%3D2026-12-16T11%3A58%3A30Z"] * 2,
        )
        self.confirm.assert_called_once()
        self.write.assert_not_called()

    def test_preview(self):
        status, out, err = self.invoke(
            ["2", "02", "1"], [OPEN | {"number": 2}, OPEN], baseline() * 2
        )
        self.assertEqual(status, 0)
        self.assertIn("--trigger [--no-check]", err)
        self.assertLess(out.index("#2"), out.index("#1"))
        self.assertIn(f"Source: fork/repo:topic {HEAD}", out)
        self.assertEqual(
            out.count("Action: add the l10n-retest label then post /retest"), 2
        )
        self.assertEqual(out.count("Result: NOT-FOUND"), 2)
        self.assertEqual(self.read.call_count, 2)
        self.assertEqual(self.requests.call_count, 2)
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
                ["--trigger", "1"], [pr], baseline(workflow={"state": "inactive"})
            )
            self.assertEqual((status, out), (1, ""))
            self.assertIn("org/repo #1 build not triggered:", err)
            self.assertIn(reason, err)
            self.assertEqual(self.requests.call_count, 2)
            self.confirm.assert_not_called()
            self.write.assert_not_called()

    def test_decline_then_confirm(self):
        first = OPEN | {"number": 978}
        second = OPEN | {"number": 980}
        for flags in ([], ["--no-check", "--max-age", "1d"]):
            with self.subTest(flags=flags):
                status, out, err = self.invoke(
                    ["--trigger", *flags, "978", "980"],
                    [first, second, second],
                    baseline() * (1 if flags else 3),
                    [("direct", "url")],
                    answers=[False, True],
                    tty=True,
                )
                self.assertEqual(status, 0)
                self.assertEqual(self.confirm.call_count, 2)
                self.assertIn("#978 declined", err)
                self.assertRegex(err, r"Skipped\s*: 1")
                self.assertRegex(err, r"Triggered\s*: 1")
                self.assertRegex(err, r"Failed\s*: 0")
                self.assertEqual(self.read.call_count, 3)
                self.write.assert_called_once_with(REPO, 980, unittest.mock.ANY)
                self.poll.assert_called_once()

    def test_decline_all_quiet(self):
        status, out, err = self.invoke(
            ["--trigger", "--no-check", "-q", "1", "2"],
            [OPEN, OPEN | {"number": 2}],
            answers=[False, False],
        )
        self.assertEqual((status, out, err), (0, "", ""))
        self.assertEqual(self.confirm.call_count, 2)
        self.requests.assert_not_called()
        self.write.assert_not_called()

    def test_confirmation_failure_stops_batch(self):
        for answer, code in [(None, 1), (OSError(), 1), (KeyboardInterrupt(), 130)]:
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
            (
                second,
                [
                    dict(
                        SUCCESS,
                        id=124,
                        run_number=43,
                        html_url=f"https://github.com/{REPO}/actions/runs/124",
                        pull_requests=[second],
                    )
                ],
                3,
            ),
            (second, [], 0),
            (Error("timeout"), [], 1),
            (KeyboardInterrupt(), [], 130),
        ]:
            status, out, err = self.invoke(
                ["--check", "1", "2"],
                self.batch_reader({1: OPEN, 2: pr}),
                baseline(runs=[SUCCESS, *runs]),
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

    @staticmethod
    def batch_reader(prs):
        def read(repo, endpoint):
            value = prs[int(endpoint.split("/")[1])]
            if isinstance(value, BaseException):
                raise value
            return value

        return read

    def test_shared_history(self):
        order = [3, 1, 5, 2, 4]
        args = ["--check", "--max-age", "30s", "3", "1", "3", "5", "2", "4", "1"]
        row = dict(SUCCESS, pull_requests=[], created_at="2026-12-16T11:59:30Z")
        prs = {n: dict(OPEN, number=n, base=dict(BASE, sha=str(n) * 40)) for n in order}
        code, out, err = self.invoke(args, self.batch_reader(prs), baseline(runs=[row]))
        self.assertEqual((code, err), (3, ""))
        self.assertCountEqual(
            self.read.call_args_list, [call(REPO, f"pulls/{n}") for n in order]
        )
        self.assertEqual(self.requests.call_count, 2)
        self.assertEqual(
            [x for x in out.splitlines() if x.startswith("PR: ")],
            [f"PR: {REPO} #{n}" for n in order],
        )
        self.assertEqual(
            [x for x in out.splitlines() if x.startswith("Master: ")],
            ["Master: " + MASTER for n in order],
        )
        self.master.assert_called_once()
        self.assertEqual(out.count("Result: RECENT"), 5)
        self.assertEqual(out.count("Snapshot: 2026-12-16T12:00:00"), 5)
        self.write.assert_not_called()
        self.confirm.assert_not_called()

    def test_history_ignores_base_sha(self):
        for flags in (["--check"], ["--trigger"], EXECUTE):
            for base in (dict(BASE, sha="f" * 40), {"ref": "master"}):
                row = dict(SUCCESS, pull_requests=[dict(OPEN, base=base)])
                code, out, err = self.invoke(
                    [*flags, "1"], [OPEN], baseline(runs=[row])
                )
                self.assertEqual(code, 3 if flags == ["--check"] else 0, err)
                self.assertIn("recent build succeeded", out + err)
                self.assertEqual(self.requests.call_count, 3 if "--yes" in flags else 2)
                self.confirm.assert_not_called()
                self.write.assert_not_called()

    def test_check_window_fallback(self):
        page = baseline()
        page[1][1]["Date"] = "Wed, 16 Dec 2026 11:58:00 GMT"
        code, out, err = self.invoke(
            ["--check", "1"], [OPEN], page + baseline(runs=[SUCCESS])
        )
        self.assertEqual((code, err), (3, ""))
        self.assertIn("RECENT", out)
        self.assertEqual(self.history_calls(), [FILTERED, actions.RUNS])
        self.assertEqual(self.requests.call_count, 3)

    def test_parallel_check_order(self):
        ready = Barrier(4, timeout=3)
        get = requests_by_endpoint(baseline())

        def fetch(repo, endpoint, **kwargs):
            ready.wait()
            if endpoint.startswith("pulls/"):
                return dict(OPEN, number=int(endpoint.split("/")[1]))
            return get(repo, endpoint, **kwargs)

        code, out, err = self.invoke(["--check", "980", "978"], fetch, fetch)
        self.assertEqual((code, err), (0, ""))
        self.assertLess(out.index("#980"), out.index("#978"))
        self.assertEqual(self.history_calls(), [FILTERED])

    def test_check_batch_invalid_pr(self):
        changed = dict(OPEN, number=2)
        for invalid in [
            dict(changed, merged=True),
            dict(changed, state="closed"),
            dict(changed, base=dict(BASE, ref="next")),
        ]:
            code, out, _ = self.invoke(
                ["--check", "1", "2", "3", "4", "5"],
                self.batch_reader(
                    {
                        1: OPEN,
                        2: invalid,
                        3: dict(OPEN, number=3),
                        4: dict(OPEN, number=4),
                    }
                ),
                baseline(),
            )
            self.assertEqual(code, 1)
            self.assertEqual(out.count("Result:"), 1)
            self.assertEqual(self.read.call_count, 4)
            self.assertEqual(self.requests.call_count, 2)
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
            {"conclusion": "timed_out"},
            {"conclusion": "cancelled"},
            {"created_at": "2026-12-16T11:49:59Z"},
        ):
            status, _, err = self.invoke(
                ["--trigger", "1"],
                [OPEN],
                baseline(runs=[recent | changes]),
                answers=[False],
            )
            self.assertEqual(status, 0)
            self.assertNotIn("warning", err)
            self.confirm.assert_called_once()
            self.write.assert_not_called()

    def test_failed_workflow_counts_as_triggered(self):
        failed = dict(SUCCESS, conclusion="failure", pull_requests=[])
        for flags, expected in [
            (["--check"], 3),
            (["--trigger", "--check"], 0),
            (EXECUTE, 0),
        ]:
            status, out, err = self.invoke(
                [*flags, "1"], [OPEN], baseline(runs=[failed]), tty=True
            )
            self.assertEqual(status, expected)
            self.assertIn("failure", out + err)
            self.assertIn(failed["html_url"], out + err)
            self.assertIn("[FAILED] Skip" if expected else "[SKIPPED]", out + err)
            self.confirm.assert_not_called()
            self.write.assert_not_called()

        status, _, err = self.invoke(
            ["--trigger", "1"],
            [OPEN, OPEN],
            baseline() + baseline(runs=[failed]),
            answers=[True],
            tty=True,
        )
        self.assertEqual(status, 0)
        self.assertIn("[TRIGGER] No matching workflow within 10m", err)
        self.assertIn("[SKIPPED]", err)
        self.write.assert_not_called()

    def test_retrigger_reason(self):
        for changes, result in [
            (dict(conclusion="cancelled"), "CANCELLED"),
            (dict(conclusion="timed_out"), "TIMED-OUT"),
            (dict(conclusion="failure", created_at="2026-12-16T11:49:59Z"), "EXPIRED"),
        ]:
            status, _, err = self.invoke(
                ["--trigger", "1"],
                [OPEN],
                baseline(runs=[SUCCESS | changes]),
                answers=[False],
                tty=True,
            )
            self.assertEqual(status, 0)
            self.assertIn("[RETRIGGER]", err)
            self.assertIn(result, err)
            self.assertIn(SUCCESS["html_url"], err)
            self.confirm.assert_called_once()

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
        for flags in ([], ["--yes"]):
            status, out, err = self.invoke(
                ["--trigger", "--no-check", *flags, "1"],
                [OPEN],
                baseline(runs=[SUCCESS]),
                [("direct", "url")],
                answers=[False],
            )
            self.assertEqual(status, 0)
            self.assertNotIn("UNKNOWN", err)
            self.assertEqual(self.requests.call_count, 3 if flags else 0)
            if flags:
                self.confirm.assert_not_called()
                self.write.assert_called_once_with(REPO, 1)
                self.poll.assert_called_once()
            else:
                self.confirm.assert_called_once()
                self.write.assert_not_called()

    def test_parallel_preflight(self):
        light = ["pulls/1", actions.WORKFLOW, FILTERED]
        full = light + ["git/ref/heads/master"]
        for flags, endpoints in [
            (["--check"], [light]),
            (EXECUTE, [full]),
            (["--trigger"], [light, full]),
            (["--trigger", "--check", "-q"], [light, full]),
        ]:
            with self.subTest(flags=flags):
                self.check_rounds(flags, endpoints)

    def check_rounds(self, flags, endpoints):
        rounds = len(endpoints)
        ready = Barrier(len(endpoints[0]), timeout=3)
        replies = requests_by_endpoint(
            baseline(runs=[dict(SUCCESS, conclusion="cancelled")]) * rounds
        )
        completed = []

        def fetch(repo, endpoint, **kwargs):
            ready.wait()
            completed.append(endpoint)
            if endpoint == "pulls/1":
                return OPEN
            return replies(repo, endpoint, **kwargs)

        def accept(*args, default_yes):
            self.assertTrue(default_yes)
            nonlocal ready
            self.assertCountEqual(completed, endpoints[0])
            ready = Barrier(len(endpoints[1]), timeout=3)
            return True

        code, _, err = self.invoke(
            [*flags, "1"], fetch, fetch, [("direct", "url")], answers=accept
        )
        self.assertEqual(code, 0, err)
        self.assertEqual(self.confirm.call_count, rounds - 1)
        for group in endpoints:
            self.assertCountEqual(completed[: len(group)], group)
            del completed[: len(group)]
        self.assertEqual(completed, [])

    def test_parallel_failure_joins_workers(self):
        endpoints = ["pulls/1", actions.WORKFLOW, FILTERED, "git/ref/heads/master"]
        for failed, error in zip(
            endpoints,
            [
                Error("timeout"),
                Error("denied", 403),
                Error("rate limit", 429),
                Error("network", 503),
            ],
            strict=True,
        ):
            others = [e for e in endpoints if e != failed]
            for order in ([failed, *others], [*others, failed]):
                with self.subTest(order=order):
                    self.check_failure(order, failed, error)

    def check_failure(self, order, failed, error):
        ready = Barrier(4, timeout=3)
        changed = Condition()
        finished = []
        workers = []
        replies = requests_by_endpoint(baseline(runs=[SUCCESS]))

        def fetch(repo, endpoint, **kwargs):
            ready.wait()
            with changed:
                self.assertTrue(
                    changed.wait_for(
                        lambda: order[len(finished)] == endpoint, timeout=3
                    )
                )
                workers.append(current_thread())
                finished.append(endpoint)
                changed.notify_all()
                if endpoint == failed:
                    raise error
                return (
                    OPEN if endpoint == "pulls/1" else replies(repo, endpoint, **kwargs)
                )

        code, out, err = self.invoke([*EXECUTE, "1", "2"], fetch, fetch)
        self.assertEqual((code, out), (1, ""))
        self.assertIn(str(error), err)
        self.assertEqual(finished, order)
        self.assertFalse(any(t.is_alive() for t in workers))
        self.read.assert_called_once_with(REPO, "pulls/1")
        self.assertEqual(self.requests.call_count, 3)
        self.write.assert_not_called()

    def test_reject_entire_page_before_skip_or_write(self):
        good = dict(SUCCESS, run_number=1614)
        high = dict(
            SUCCESS,
            id=124,
            run_number=9000,
            html_url=f"https://github.com/{REPO}/actions/runs/124",
        )
        for bad in [
            dict(high, workflow_id=8),
            dict(high, workflow_id=7.0),
            dict(high, repository=SOURCE["repo"]),
            dict(high, event="push"),
            *[
                {k: v for k, v in high.items() if k != missing}
                for missing in ("workflow_id", "repository", "event")
            ],
        ]:
            for flags, refresh in [
                (["--trigger"], False),
                (["--trigger"], True),
                (["--check"], False),
                ([*EXECUTE, "--no-check"], False),
            ]:
                pages = [[bad]] if "--no-check" in flags else [[bad, good], [good, bad]]
                for rows in pages:
                    with self.subTest(flags=flags, refresh=refresh, rows=rows):
                        rounds = 1 + int(refresh)
                        code, out, err = self.invoke(
                            [*flags, "1", "2"],
                            [OPEN] * rounds,
                            (baseline() if refresh else []) + baseline(runs=rows),
                            answers=[True],
                        )
                        self.assertEqual((code, out), (1, ""))
                        self.assertIn("invalid baseline snapshot", err)
                        self.assertEqual(self.confirm.call_count, int(refresh))
                        if flags == ["--check"]:
                            self.assertIn(
                                call(REPO, "pulls/1"), self.read.call_args_list
                            )
                        else:
                            self.assertEqual(
                                self.read.call_args_list,
                                [call(REPO, "pulls/1")] * rounds,
                            )
                        self.assertEqual(
                            self.requests.call_count,
                            3 * rounds - int("--yes" not in flags),
                        )
                        self.write.assert_not_called()

            for probe, fallback in [
                ([bad], None),
                ([good], [good, bad]),
                ([good], [bad, good]),
            ]:
                with self.subTest(probe=probe, fallback=fallback):
                    code, out, err = self.invoke(
                        [*EXECUTE, "1", "2"], [OPEN], empty_history(probe, fallback)
                    )
                    self.assertEqual((code, out), (1, ""))
                    self.assertIn("invalid baseline snapshot", err)
                    self.assertEqual(
                        self.history_calls(),
                        [FILTERED, actions.LATEST]
                        + ([actions.RUNS] if fallback else []),
                    )
                    self.read.assert_called_once_with(REPO, "pulls/1")
                    self.write.assert_not_called()

    def test_conflicting_fallback(self):
        recent = dict(SUCCESS, run_number=1615, created_at="2026-12-16T12:00:00Z")
        other = dict(
            SUCCESS, id=124, html_url=f"https://github.com/{REPO}/actions/runs/124"
        )
        for rows in (
            [],
            [dict(other, run_number=1614)],
            [dict(other, run_number=1615)],
            [dict(recent, run_number=1616)],
        ):
            with self.subTest(rows=rows):
                code, out, err = self.invoke(
                    [*EXECUTE, "1", "2"], [OPEN], empty_history([recent], rows)
                )
                self.assertEqual((code, out), (1, ""))
                self.assertIn("conflicting baseline snapshots", err)
                self.assertEqual(
                    self.history_calls(), [FILTERED, actions.LATEST, actions.RUNS]
                )
                self.read.assert_called_once_with(REPO, "pulls/1")
                self.write.assert_not_called()

    def test_old_probe_is_only_a_cutoff(self):
        old = dict(
            SUCCESS, created_at="2026-12-16T11:49:59Z", pull_requests=[{"number": 2}]
        )
        get = empty_history([old], None)
        get(REPO, actions.LATEST)[0]["total_count"] = 101
        code, _, err = self.invoke([*EXECUTE, "1"], [OPEN], get, [("direct", "url")])
        self.assertEqual((code, err), (0, ""))
        snap = self.poll.call_args.args[0]
        self.assertEqual((snap.latest, snap.ids), (42, {123}))
        self.assertEqual((snap.runs, snap.total), ([], 0))

    def test_empty_filtered_page(self):
        for latest, retry in [
            ([], False),
            ([dict(SUCCESS, created_at="2026-12-16T11:49:59Z")], False),
            ([dict(SUCCESS, created_at="2026-12-16T11:50:00Z")], True),
            ([SUCCESS], True),
            ([dict(SUCCESS, created_at=None)], True),
        ]:
            with self.subTest(latest=latest):
                code, _, err = self.invoke(
                    ["--trigger", "1"],
                    [OPEN, OPEN],
                    empty_history(latest, [SUCCESS]),
                    [("direct", "url")],
                    answers=[True],
                )
                self.assertEqual(code, 0, err)
                calls = [FILTERED, FILTERED, actions.LATEST]
                if retry:
                    calls.append(actions.RUNS)
                    self.write.assert_not_called()
                    self.assertIn("recent build succeeded", err)
                else:
                    snap = self.poll.call_args.args[0]
                    self.assertEqual(snap.latest, 42 if latest else 0)
                    self.assertEqual(snap.ids, {123} if latest else set())
                self.assertEqual(self.history_calls(), calls)
                self.assertEqual(self.requests.call_count, 3 + len(calls))

    def test_truncated_filtered_history(self):
        rows = [
            dict(
                SUCCESS,
                id=i,
                run_number=i,
                html_url=f"https://github.com/{REPO}/actions/runs/{i}",
                pull_requests=[{"number": 2}],
            )
            for i in range(100, 0, -1)
        ]
        replies = baseline(runs=rows)
        replies[1][0]["total_count"] = 101
        code, _, err = self.invoke(
            [*EXECUTE, "1"], [OPEN], replies, [("direct", "url")]
        )
        self.assertEqual(code, 0, err)
        self.assertIn("truncated history", err)
        self.assertEqual(self.history_calls(), [FILTERED])
        self.assertEqual(self.poll.call_args.args[0].latest, 100)

    def test_clean_page_accepts_next_run(self):
        good = dict(SUCCESS, run_number=1614, conclusion="cancelled")
        code, _, err = self.invoke(
            [*EXECUTE, "1"], [OPEN], baseline(runs=[good]), [("direct", "url")]
        )
        self.assertEqual(code, 0, err)
        snap = self.poll.call_args.args[0]
        url = f"https://github.com/{REPO}/actions/runs/124"
        fresh = dict(
            SUCCESS,
            id=124,
            run_number=1615,
            created_at="2026-12-16T12:00:01Z",
            html_url=url,
        )
        with patch.object(actions, "job_evidence", return_value=True):
            self.assertEqual(snap.match([fresh]), ("direct", url))

    def test_force_ignores_max_age(self):
        for flags, age in [([], "10"), (["--yes"], "0"), (["--yes"], "30s")]:
            with self.subTest(flags=flags, age=age):
                status, _, err = self.invoke(
                    ["--trigger", "--max-age", age, "--no-check", *flags, "1"],
                    [OPEN, OPEN],
                    baseline(runs=[SUCCESS]),
                    [("direct", "url")],
                    answers=[True],
                )
                self.assertEqual((status, err), (0, ""))
                self.assertEqual(self.confirm.call_count, 0 if flags else 1)
                self.assertEqual(self.requests.call_count, 3)
                self.requests.assert_any_call(REPO, actions.LATEST, headers=True)
                self.write.assert_called_once_with(REPO, 1)

    def test_forced_parallel_reads(self):
        ready = Barrier(4, timeout=3)
        get = requests_by_endpoint(baseline(), forced=True)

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
            replies,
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
                    replies,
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
            (OPEN, baseline(workflow=Error("timeout"))),
        ]:
            if requests and isinstance(requests[0], dict):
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
                initial = baseline()
                if requests:
                    initial[2] = requests[2]
                status, out, err = self.invoke(
                    ["--trigger", "1", "2"],
                    [OPEN, pr],
                    # Only the post-confirmation round reads the master ref.
                    initial + (requests or baseline()),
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
