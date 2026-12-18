import unittest
from types import SimpleNamespace
from unittest.mock import patch

from pr_tools import dispatch as d
from pr_tools.common import Error, RequestTimeout, TransportError

SNAP = SimpleNamespace(repo="org/repo", number=1, workflow=7, master="a" * 40)
URL = "https://github.com/org/repo/actions/runs/123"
REPLY = dict(
    workflow_run_id=123,
    html_url=URL,
    run_url="https://api.github.com/repos/org/repo/actions/runs/123",
)
RUN = dict(
    id=123,
    html_url=URL,
    repository={"full_name": SNAP.repo},
    workflow_id=7,
    event="workflow_dispatch",
    display_title="L10n retest PR #1",
    head_branch="master",
    head_sha="b" * 40,
)


@patch.object(d, "api")
class DispatchTests(unittest.TestCase):
    def test_contract(self, api):
        api.return_value = REPLY
        self.assertEqual(d.dispatch(SNAP), 123)
        api.assert_called_once_with(
            "org/repo",
            "actions/workflows/l10n.yml/dispatches",
            method="POST",
            api_version="2026-03-10",
            data={"ref": "master", "inputs": {"pr": "1"}},
        )

    def test_no_retry(self, api):
        for value in (
            None,
            {},
            *[REPLY | {"workflow_run_id": v} for v in (True, 0, -1, "1")],
            REPLY | {"html_url": "secret"},
            REPLY | {"run_url": "secret"},
            Error("invalid JSON"),
            RequestTimeout("timeout"),
            Error("server", 503),
            Error("denied", 403),
        ):
            api.reset_mock()
            api.side_effect = [value]
            with self.assertRaisesRegex(
                Error,
                "rejected" if getattr(value, "status", None) == 403 else "unconfirmed",
            ) as ctx:
                d.dispatch(SNAP)
            self.assertNotIn("secret", str(ctx.exception))
            api.assert_called_once()

    def test_verify(self, api):
        api.side_effect = [Error("pending", 404), TransportError("EOF"), RUN]
        with patch.object(d.time, "sleep"):
            self.assertEqual(d.verify_run(SNAP, 123), "b" * 40)
        for call in api.call_args_list:
            self.assertEqual(call.args, ("org/repo", "actions/runs/123"))
        api.side_effect = [Error("pending", 404)]
        with (
            patch.object(d.time, "monotonic", side_effect=[0, 59, 60, 60]),
            patch.object(d.time, "sleep"),
            self.assertRaisesRegex(Error, "timed out"),
        ):
            d.verify_run(SNAP, 123)

    @patch.object(d.time, "sleep")
    def test_pending_metadata(self, sleep, api):
        api.side_effect = [
            {key: None for key in RUN},
            RUN | {"display_title": "git-l10n"},
            RUN,
        ]
        self.assertEqual(d.verify_run(SNAP, 123), RUN["head_sha"])
        self.assertEqual(sleep.call_count, 2)
        self.assertEqual(api.call_count, 3)
        for request in api.call_args_list:
            self.assertEqual(request.args, (SNAP.repo, "actions/runs/123"))
            self.assertNotIn("method", request.kwargs)

    def test_pending_timeout(self, api):
        api.return_value = RUN | {"head_sha": None, "display_title": "secret"}
        with (
            patch.object(d.time, "monotonic", side_effect=[0, 59, 59, 59, 60]),
            patch.object(d.time, "sleep") as sleep,
            self.assertRaisesRegex(Error, "timed out.*head_sha, display_title") as ctx,
        ):
            d.verify_run(SNAP, 123)
        sleep.assert_called_once_with(1)
        self.assertNotIn("secret", str(ctx.exception))

    def test_reject_mismatch(self, api):
        for key, value in dict(
            id=True,
            html_url="secret",
            repository={"full_name": "other/repo"},
            workflow_id=8,
            event="push",
            head_branch="next",
            head_sha="invalid",
            display_title="L10n retest PR #10",
        ).items():
            api.reset_mock()
            api.return_value = RUN | {key: value}
            with self.assertRaisesRegex(Error, key):
                d.verify_run(SNAP, 123)
            api.assert_called_once()
        api.side_effect = [Error("denied", 403)]
        with self.assertRaisesRegex(Error, "denied"):
            d.verify_run(SNAP, 123)
