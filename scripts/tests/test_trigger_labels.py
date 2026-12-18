import io
import runpy
import sys
import unittest
from unittest.mock import patch

from pr_tools import actions, common, labels
from pr_tools.common import Error, RequestTimeout

from .test_pr_trigger import (
    BASE,
    HEAD,
    MASTER,
    NOW,
    OPEN,
    REPO,
    SOURCE,
    SUCCESS,
    baseline,
)

UNFILTERED = dict(
    OPEN, base=dict(BASE, repo=dict(full_name=REPO, default_branch="master"))
)
LABEL = {"name": "l10n-retest"}
REMOVE = "issues/1/labels/l10n-retest"
OTHER = {"name": "other"}
PR = dict(
    OPEN,
    labels=[OTHER],
    base=dict(BASE, repo=dict(full_name=REPO, default_branch="L10N-main")),
)
RUN = dict(SUCCESS, created_at="2026-12-16T12:00:01Z")
CHECK = dict(name=actions.CHECK, status="queued", conclusion=None)
CLEANUP = dict(CHECK, name=actions.CLEANUP)
SKIP = dict(CLEANUP, status="completed", conclusion="skipped")
IGNORE = dict(SKIP, name=actions.IGNORE)
URL = RUN["html_url"]


class LabelTest(unittest.TestCase):
    def invoke(
        self,
        *flags,
        trigger=True,
        pulls=(PR, PR, PR),
        history=(),
        pages=None,
        runs=(RUN,),
        jobs=None,
        answers=(True,),
        overrides=None,
        numbers=("1",),
    ):
        prs = iter(pulls)
        self.writes = []
        self.paths = []
        self.now = 0

        def sleep(seconds):
            self.now += seconds

        def fetch(repo, path, *, method="GET", data=None, **kwargs):
            self.paths.append(path)
            if method != "GET":
                self.writes.append((method, path, data))
            if overrides and path in overrides:
                result = overrides[path]
                if isinstance(result, Exception):
                    raise result
                return result
            if path == "pulls/1":
                return next(prs)
            if path == actions.WORKFLOW:
                return baseline()[0]
            if path.startswith(actions.RUNS_PATH):
                if kwargs.get("headers"):
                    if pages is not None:
                        return next(pages)
                    return baseline(runs=history)[1]
                return baseline(runs=runs)[1][0]
            if path.endswith("/jobs?per_page=100"):
                rows = (
                    jobs(int(path.split("/")[2]), self.now)
                    if jobs
                    else [CHECK, CLEANUP]
                )
                return dict(total_count=len(rows), jobs=rows)
            return {
                REMOVE: [OTHER],
                "issues/1/comments": {"id": 5},
                "labels/l10n-retest": LABEL,
                "issues/1/labels": [OTHER, LABEL],
            }[path]

        script = str(common.SCRIPTS_DIR / "pr-trigger.py")
        with (
            patch.object(common, "repository", return_value=REPO),
            patch("subprocess.run", side_effect=AssertionError("unexpected gh")),
            patch.object(actions, "api", fetch),
            patch.object(labels, "api", fetch),
            patch.object(common, "api", fetch),
            patch.object(actions, "_utcnow", return_value=NOW),
            patch.object(actions.time, "monotonic", lambda: self.now),
            patch.object(actions.time, "sleep", sleep),
            patch("pr_tools.confirm.confirm", side_effect=answers) as self.confirm,
            patch.object(
                sys,
                "argv",
                [script, *(["--trigger"] if trigger else []), *flags, *numbers],
            ),
            patch.object(sys, "stdout", io.StringIO()) as out,
            patch.object(sys, "stderr", io.StringIO()) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(script, run_name="__main__")
        self.out, self.err = out.getvalue(), err.getvalue()
        self.assertNotIn("git/ref/heads/master", self.paths)
        self.assertFalse(any("dispatch" in path for path in self.paths))
        self.assertLessEqual(
            self.writes.count(("POST", "issues/1/labels", {"labels": ["l10n-retest"]})),
            1,
        )
        return result.exception.code

    def test_display_only_base(self):
        for value in (None, "invalid\\nbase", 42):
            pr = dict(PR, base=dict(BASE, sha=value))
            for flags in ([], ["--check"], ["--use-close-reopen"]):
                self.assertEqual(
                    self.invoke(*flags, trigger=False, pulls=[pr]), 0, self.err
                )
                self.assertIn("PR base: -", self.out)
                self.assertNotIn("invalid", self.out)
                self.assertEqual(self.writes, [])

    def test_master_movement_does_not_change_target(self):
        stale = dict(PR, base=dict(BASE, sha="c" * 40))
        missing = dict(PR, base={k: v for k, v in BASE.items() if k != "sha"})
        for flags in (
            [],
            ["--no-check"],
            ["--use-close-reopen", "--no-comment", "--no-check"],
        ):
            for links, mode in (
                ([stale], "direct"),
                ([missing], "direct"),
                ([], "indirect"),
            ):
                with (
                    self.subTest(flags=flags, mode=mode),
                    patch("pr_tools.restore.close_and_reopen", return_value=missing),
                ):
                    self.assertEqual(
                        self.invoke(
                            *flags,
                            pulls=[stale, PR, missing],
                            runs=[dict(RUN, pull_requests=links)],
                        ),
                        0,
                        self.err,
                    )
                    self.confirm.assert_called_once()
                    self.assertIn("c" * 40, self.confirm.call_args.args[0])
                    self.assertEqual(self.out, f"#1 master={MASTER} {mode} {URL}\n")
        self.assertEqual(self.invoke("--no-check", pulls=[missing] * 3), 0, self.err)
        self.assertEqual(self.out, f"#1 master=- direct {URL}\n")

    def test_any_target_branch(self):
        target = dict(PR, base=dict(PR["base"], ref="release/2.x"))
        run = dict(RUN, pull_requests=[target])
        history = [dict(SUCCESS, pull_requests=[target])]
        self.assertEqual(self.invoke(trigger=False, pulls=[target]), 0, self.err)
        self.assertIn("Target: release/2.x", self.out)
        self.assertEqual(
            self.invoke("--check", trigger=False, pulls=[target], history=history),
            3,
            self.err,
        )
        self.assertEqual(
            self.invoke("--check", trigger=False, pulls=[target], history=[SUCCESS]),
            0,
            self.err,
        )
        for flags in ((), ("--use-close-reopen",)):
            with (
                self.subTest(flags=flags),
                patch("pr_tools.restore.close_and_reopen", return_value=target),
            ):
                self.assertEqual(
                    self.invoke(
                        "--no-check", *flags, pulls=[PR, target, target], runs=[run]
                    ),
                    0,
                    self.err,
                )
                self.assertEqual(self.out, f"#1 release/2.x={MASTER} direct {URL}\n")
                self.assertFalse(any("git/ref/" in path for path in self.paths))

    def test_target_ref_is_optional(self):
        pr = dict(PR, base={"repo": PR["base"]["repo"]})
        run = dict(RUN, pull_requests=[dict(number=1, head=SOURCE)])
        self.assertEqual(
            self.invoke("--no-check", pulls=[pr] * 3, runs=[run]), 0, self.err
        )
        self.assertEqual(self.out, f"#1 base=- direct {URL}\n")

    def test_direct_run_still_checks_head(self):
        link = dict(PR, head=dict(SOURCE, sha="d" * 40))
        self.assertEqual(
            self.invoke("--no-check", runs=[dict(RUN, pull_requests=[link])]), 1
        )
        self.assertIn("timed out", self.err)
        self.assertEqual(self.out, "")

    def test_baseline_cannot_regress(self):
        first = baseline(runs=[SUCCESS])[1]
        for second in (
            baseline()[1],
            (first[0], {"Date": "Wed, 16 Dec 2026 11:59:59 GMT"}),
        ):
            self.assertEqual(
                self.invoke("--yes", "--no-check", pages=iter([first, second])), 1
            )
            self.assertIn("baseline moved backwards", self.err)
            self.assertEqual(self.writes, [])

    def test_known_id_stays_excluded_after_refresh(self):
        next_run = dict(SUCCESS, id=124, run_number=43)
        pages = iter([baseline(runs=[row])[1] for row in (SUCCESS, next_run)])
        self.assertEqual(
            self.invoke("--no-check", pages=pages, runs=[dict(RUN, run_number=44)]), 1
        )
        self.assertIn("timed out", self.err)
        self.assertEqual(self.out, "")

    def test_append_once(self):
        self.assertEqual(self.invoke(numbers=("1", "01")), 0, self.err)
        self.assertEqual(self.out, f"#1 master={MASTER} direct {URL}\n")
        self.assertEqual(
            self.writes,
            [
                ("POST", "issues/1/labels", {"labels": ["l10n-retest"]}),
                ("POST", "issues/1/comments", {"body": "/retest"}),
            ],
        )
        self.assertEqual(
            self.paths[self.paths.index("issues/1/labels") + 1], "issues/1/comments"
        )
        self.assertIn("actions/runs/123/attempts/1/jobs?per_page=100", self.paths)
        self.assertIn(actions.LATEST, self.paths)
        self.assertIn("l10n-retest", self.confirm.call_args.args[0])
        self.assertEqual(PR["labels"], [OTHER])

    def test_force_indirect(self):
        self.assertEqual(
            self.invoke(
                "--no-comment",
                "--yes",
                "--no-check",
                "-q",
                runs=[dict(RUN, pull_requests=[])],
            ),
            0,
            self.err,
        )
        self.assertEqual(self.out, URL + "\n")
        self.assertIn("base unverified", self.err)
        self.assertIn(actions.LATEST, self.paths)
        self.assertEqual(len(self.writes), 1)
        self.confirm.assert_not_called()

    def test_read_only_paths(self):
        for opts, code, reason in [
            (dict(answers=[False]), 0, "declined"),
            (dict(history=[SUCCESS]), 0, "skipped"),
            (dict(pulls=[UNFILTERED]), 1, "filters"),
            (
                dict(pulls=[PR, dict(PR, labels=[LABEL])], answers=[True, False]),
                0,
                "declined",
            ),
            (
                dict(pulls=[dict(PR, labels=[LABEL])], history=[SUCCESS]),
                0,
                "skipped",
            ),
            (
                dict(overrides={"labels/l10n-retest": Error("missing", 404)}),
                1,
                "Create",
            ),
            (
                dict(overrides={"labels/l10n-retest": Error("permission", 403)}),
                1,
                "permission",
            ),
        ]:
            with self.subTest(reason=reason):
                self.assertEqual(self.invoke(**opts), code, self.err)
                self.assertIn(reason, self.err)
                self.assertEqual(self.writes, [])

    def test_remove_only_retest_then_refresh_baseline(self):
        tagged = dict(PR, labels=[OTHER, LABEL])
        for response in ([OTHER], Error("already gone", 404)):
            self.assertEqual(
                self.invoke(
                    "--no-comment",
                    pulls=[tagged, tagged, PR, PR],
                    overrides={REMOVE: response},
                ),
                0,
                self.err,
            )
            self.assertEqual(
                self.writes,
                [
                    ("DELETE", REMOVE, None),
                    ("POST", "issues/1/labels", {"labels": ["l10n-retest"]}),
                ],
            )
            between = self.paths[
                self.paths.index(REMOVE) + 1 : self.paths.index("issues/1/labels")
            ]
            for path in (
                "pulls/1",
                actions.WORKFLOW,
                actions.LATEST,
                "labels/l10n-retest",
            ):
                self.assertIn(path, between)
            self.assertIn("remove existing", self.confirm.call_args.args[0])
        self.assertEqual(
            self.invoke(
                "--yes",
                "--no-check",
                "--no-comment",
                pulls=[tagged, tagged, PR, PR],
                pages=iter([baseline()[1], baseline()[1], baseline(runs=[SUCCESS])[1]]),
            ),
            1,
        )
        self.assertIn("timed out", self.err)
        self.assertEqual(len(self.writes), 2)

    def test_cleanup_races(self):
        tagged = dict(PR, labels=[LABEL])
        for reply, latest in [
            (Error("denied", 403), PR),
            (RequestTimeout("timeout"), PR),
            ([LABEL], PR),
            ([], tagged),
            (Error("gone", 404), tagged),
            ([], dict(PR, head=dict(SOURCE, sha="c" * 40))),
        ]:
            self.assertEqual(
                self.invoke(
                    "--yes",
                    "--no-check",
                    pulls=[tagged, tagged, latest],
                    overrides={REMOVE: reply},
                ),
                1,
            )
            self.assertEqual(self.writes, [("DELETE", REMOVE, None)])
        self.assertEqual(
            self.invoke("--no-comment", pulls=[tagged, PR, PR]), 0, self.err
        )
        self.assertNotIn(REMOVE, self.paths)
        self.assertEqual(
            self.invoke(
                "--max-age",
                "0",
                pulls=[tagged, tagged, PR],
                pages=iter([baseline()[1], baseline()[1], baseline(runs=[SUCCESS])[1]]),
            ),
            0,
            self.err,
        )
        self.assertEqual(self.writes, [("DELETE", REMOVE, None)])
        self.assertIn("skipped", self.err)

    def test_read_only_modes_respect_existing_label(self):
        tagged = dict(PR, labels=[LABEL])
        for flags, status in [([], 0), (["--check"], 3)]:
            for history, expected in [([], 0), ([SUCCESS], status)]:
                self.assertEqual(
                    self.invoke(*flags, trigger=False, pulls=[tagged], history=history),
                    expected,
                    self.err,
                )
                self.assertIn("already present", self.err)
                self.assertEqual(self.writes, [])
                self.confirm.assert_not_called()
                if history:
                    self.assertIn(URL, self.out)
                else:
                    self.assertIn("remove and re-add", self.err)
                    if not flags:
                        self.assertIn("remove existing", self.out)
        self.assertEqual(
            self.invoke("--use-close-reopen", trigger=False, pulls=[tagged]), 0
        )
        self.assertIn("close and reopen", self.out)
        self.assertNotIn("already present", self.err)

    def test_filter(self):
        labels.eligible("org/GIT-PO", UNFILTERED)
        labels.eligible(REPO, dict(UNFILTERED, head=dict(SOURCE, ref="x-L10N")))
        with self.assertRaises(Error):
            labels.eligible(
                REPO,
                dict(UNFILTERED, head=dict(SOURCE, repo=dict(full_name="fork/git-po"))),
            )

    def test_changed_head(self):
        changed = dict(PR, head=dict(SOURCE, sha="c" * 40))
        self.assertEqual(
            self.invoke(pulls=[PR, changed], answers=[True, False]), 0, self.err
        )
        self.assertEqual(self.confirm.call_count, 2)
        self.assertIn(HEAD, self.confirm.call_args_list[0].args[0])
        self.assertEqual(self.writes, [])
        self.assertEqual(self.invoke(pulls=[PR, PR, changed]), 1)
        self.assertIn("review range changed", self.err)
        self.assertEqual(self.out, "")

    def test_denied_jobs_read_stops_before_writes(self):
        for error in (
            Error("HTTP 401", 401),
            Error("HTTP 403", 403),
            common.AuthenticationError("gh authentication required"),
        ):

            def denied(uid, now, error=error):
                raise error

            for trigger in (True, False):
                flags = ["--yes"] if trigger else ["--check"]
                self.assertEqual(
                    self.invoke(
                        *flags,
                        trigger=trigger,
                        history=[SUCCESS],
                        jobs=denied,
                        numbers=("1", "2"),
                    ),
                    1,
                )
                self.assertIn(str(error), self.err)
                self.assertNotIn("UNKNOWN", self.err)
                self.assertEqual(self.writes, [])
                self.confirm.assert_not_called()

    def test_denial_during_revalidation(self):
        def jobs(uid, now):
            if self.confirm.called:
                raise Error("HTTP 403", 403)
            return []

        self.assertEqual(self.invoke(history=[SUCCESS], jobs=jobs), 1)
        self.confirm.assert_called_once()
        self.assertIn("HTTP 403", self.err)
        self.assertEqual(self.writes, [])

    def test_label_lifetime_does_not_control_verification(self):
        tagged = dict(PR, labels=[LABEL, OTHER])
        for after in (PR, tagged):
            self.assertEqual(
                self.invoke("--yes", "--no-check", pulls=[tagged, tagged, PR, after]),
                0,
                self.err,
            )
            self.assertEqual(
                [path for _, path, _ in self.writes],
                [REMOVE, "issues/1/labels", "issues/1/comments"],
            )
            self.assertEqual(
                self.paths[self.paths.index("issues/1/labels") + 1], "issues/1/comments"
            )
            self.assertIn(URL, self.out)

    def test_comment_and_verification_both_fail(self):
        self.assertEqual(
            self.invoke(runs=[], overrides={"issues/1/comments": Error("denied", 403)}),
            1,
        )
        self.assertIn("comment failed or unconfirmed", self.err)
        self.assertIn("run unconfirmed", self.err)
        self.assertEqual(self.out, "")
        self.assertEqual(len(self.writes), 2)

    def test_write_failures(self):
        for failure in (
            RequestTimeout("timeout"),
            None,
            {},
            common.InvalidJSON("invalid", 201),
        ):
            self.assertEqual(
                self.invoke(
                    "-q", numbers=("1", "2"), overrides={"issues/1/comments": failure}
                ),
                1,
            )
            self.assertEqual(len(self.writes), 2)
            self.assertEqual(self.out, URL + "\n")
            self.assertNotIn("pulls/2", self.paths)
            self.assertIn("comment failed or unconfirmed", self.err)
        self.assertEqual(
            self.invoke(overrides={"issues/1/labels": Error("denied", 403)}), 1
        )
        self.assertNotIn("issues/1/comments", self.paths)
        self.assertEqual(len(self.writes), 1)
        self.assertIn("label rejected", self.err)
        for failure in (
            None,
            [OTHER],
            common.InvalidJSON("invalid", 200),
            Error("down", 503),
            RequestTimeout("timeout"),
        ):
            self.assertEqual(
                self.invoke(overrides={"issues/1/labels": failure}), 0, self.err
            )
            self.assertIn("write unconfirmed", self.err)
            self.assertNotIn("issues/1/comments", self.paths)
            self.assertEqual(len(self.writes), 1)

    def test_disappearing_candidate_needs_explicit_exclusion(self):
        other = dict(RUN, id=124, run_number=43, html_url=URL[:-1] + "4")
        for returns in (False, True):

            def page(snap, deadline, page, returns=returns):
                visible = not self.now or (returns and self.now >= 6)
                return baseline(runs=[RUN, other] if visible else [RUN])[1][0]

            def jobs(uid, now):
                if uid == 123:
                    return [CHECK, CLEANUP]
                return [IGNORE] if now else []

            with patch.object(actions, "_page", page):
                code = self.invoke(jobs=jobs)
            if returns:
                self.assertEqual((code, self.now), (0, 6))
                self.assertIn(URL, self.out)
            else:
                self.assertEqual((code, self.now, self.out), (1, 60, ""))
                self.assertIn(URL, self.err)
                self.assertIn(other["html_url"], self.err)

    def test_pending_and_ambiguous(self):
        other = dict(RUN, id=124, run_number=43, html_url=URL[:-1] + "4")
        for final, code in [
            ([CHECK, SKIP], 0),
            ([IGNORE], 0),
            ([CHECK, CLEANUP], 1),
            ([], 1),
        ]:

            def jobs(uid, now, final=final):
                if uid == 123:
                    return [CHECK, CLEANUP]
                if not now:
                    raise Error("unavailable", 503)
                return [] if now == 3 else final

            self.assertEqual(self.invoke(runs=[RUN, other], jobs=jobs), code, self.err)
            self.assertGreaterEqual(self.now, 6)
            if code:
                self.assertIn(URL, self.err)
                self.assertIn(other["html_url"], self.err)
                self.assertEqual(self.out, "")
            else:
                self.assertIn(URL, self.out)

    def test_existing_failure_survives_unrelated_label(self):
        latest = dict(
            SUCCESS,
            id=124,
            run_number=43,
            conclusion="skipped",
            html_url=URL[:-1] + "4",
        )
        failed = dict(SUCCESS, conclusion="failure", run_attempt=2)
        self.assertEqual(
            self.invoke(
                history=[latest, failed],
                jobs=lambda uid, now: [IGNORE] if uid == 124 else [CHECK, SKIP],
            ),
            0,
            self.err,
        )
        self.assertIn("reported failure", self.err)
        self.assertIn(URL, self.err)
        self.assertIn("actions/runs/123/attempts/2/jobs?per_page=100", self.paths)
        self.assertEqual(self.writes, [])

    def test_reopen_ignores_unrelated_label(self):
        with patch("pr_tools.restore.close_and_reopen", return_value=PR) as reopen:
            self.assertEqual(
                self.invoke(
                    "--use-close-reopen",
                    "--no-comment",
                    "--yes",
                    "--no-check",
                    jobs=lambda uid, now: [IGNORE],
                ),
                1,
            )
        reopen.assert_called_once()
        self.assertNotIn("labels/l10n-retest", self.paths)
        self.assertEqual(self.out, "")
        self.assertIn("timed out", self.err)

    def test_batch_stops_after_first_error(self):
        self.assertEqual(
            self.invoke(
                "--yes",
                "-q",
                numbers=["1", "2", "3"],
                overrides={"pulls/2": Error("denied", 403)},
            ),
            1,
        )
        self.assertEqual(self.out, URL + "\n")
        self.assertIn("denied", self.err)
        self.assertNotIn("pulls/3", self.paths)

    def test_no_proof(self):
        for rows in (
            [CHECK, SKIP],
            [CHECK, dict(CLEANUP, status="completed", conclusion="cancelled")],
            [IGNORE],
            [CHECK],
            [],
        ):
            self.assertEqual(self.invoke(jobs=lambda uid, now, rows=rows: rows), 1)
            self.assertEqual(self.now, 60)
            self.assertEqual(self.out, "")
            self.assertEqual(len(self.writes), 2)
        with patch.object(
            actions, "api", return_value=dict(total_count=1, jobs=[IGNORE])
        ):
            self.assertFalse(actions.job_evidence(REPO, RUN))
