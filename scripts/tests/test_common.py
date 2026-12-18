import contextlib
import io
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from pr_tools import common as pr


class CommonTests(unittest.TestCase):
    def test_config_location(self):
        expected = Path(__file__).resolve().parents[1] / "github.toml"
        self.assertEqual(pr.CONFIG, expected)
        self.assertTrue(expected.is_file())

    def test_commands_from_another_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            for name in ("pr-list.py", "pr-comment.py", "pr-trigger.py"):
                with self.subTest(command=name):
                    result = subprocess.run(
                        [
                            sys.executable,
                            "-E",
                            "-B",
                            "-S",
                            pr.SCRIPTS_DIR / name,
                            "--help",
                        ],
                        cwd=tmp,
                        capture_output=True,
                        text=True,
                        timeout=10,
                    )
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertIn(name, result.stdout)

    @patch("pr_tools.common.subprocess.run")
    def test_repository(self, run):
        with tempfile.TemporaryDirectory() as tmp, contextlib.chdir(tmp):
            self.assertEqual(pr.repository(), "git-l10n/git-po")
            path = Path(tmp) / "github.toml"
            with patch.object(pr, "CONFIG", path):
                self.assertEqual(pr.repository(), pr.DEFAULT)
                path.symlink_to("missing.toml")
                with self.assertRaises(pr.Error):
                    pr.repository()
                path.unlink()
                path.write_text("")
                self.assertEqual(pr.repository(), pr.DEFAULT)
                path.write_text('repository = "org/name.git"')
                self.assertEqual(pr.repository(), "org/name.git")
                for bad in ["1", "[", '"a/.."', '"a/b/c"', '"a/b "', '"a/b?"']:
                    path.write_text("repository = " + bad)
                    with self.assertRaises(pr.Error):
                        pr.repository()
                path.unlink()
                path.mkdir()
                with self.assertRaises(pr.Error):
                    pr.repository()
        run.assert_not_called()

    @patch("pr_tools.common.subprocess.run")
    def test_request(self, run):
        raw = b"HTTP/2.0 200 OK\r\nDate: now\r\n\r\n{}"
        run.return_value = subprocess.CompletedProcess([], 0, raw, b"secret")
        value, headers = pr.api("a/b", "pulls/1", headers=True)
        self.assertEqual((value, headers["date"]), ({}, "now"))
        self.assertIn("repos/a/b/pulls/1", run.call_args.args[0])
        self.assertEqual(run.call_args.kwargs["timeout"], 15)
        pr.api("a/b", "pulls/1", timeout=2)
        self.assertEqual(run.call_args.kwargs["timeout"], 2)
        self.assertNotIn("-H", run.call_args.args[0])
        value, headers = pr.api(
            "a/b",
            "dispatches",
            method="POST",
            data={},
            headers=True,
            api_version="2026-03-10",
        )
        args = run.call_args.args[0]
        self.assertEqual(args[args.index("-H") + 1], "X-GitHub-Api-Version: 2026-03-10")
        self.assertEqual((value, headers["date"]), ({}, "now"))
        self.assertEqual(run.call_args.kwargs["input"], b"{}")

    @patch("pr_tools.common.subprocess.run")
    def test_safe_errors(self, run):
        stream = io.StringIO()
        for failure in (
            FileNotFoundError("secret"),
            KeyboardInterrupt(),
            subprocess.TimeoutExpired("secret", 15),
            subprocess.CompletedProcess([], 1, b"HTTP/2 401\n\nsecret"),
            subprocess.CompletedProcess([], 0, b"HTTP/2 200\n\nsecret"),
        ):
            run.side_effect = [failure]
            with contextlib.redirect_stdout(stream), contextlib.redirect_stderr(stream):
                with self.assertRaises((pr.Error, KeyboardInterrupt)) as caught:
                    pr.api("a/b", "pulls/1", method="POST", data={"body": "secret"})
            self.assertNotIn("secret", str(caught.exception))
            if isinstance(caught.exception, pr.Error):
                self.assertIn("a/b POST pulls/1", str(caught.exception))
        self.assertEqual(stream.getvalue(), "")

    def test_transport_error(self):
        failure = subprocess.CompletedProcess(
            [], 1, b"", b"secret: connection reset by peer"
        )
        with self.assertRaisesRegex(pr.TransportError, "^test: gh failed$"):
            pr.decode(failure, "test", False)

    def test_headerless_failures(self):
        for code, detail, reason in (
            (4, b"secret: EOF", "gh authentication required"),
            (2, b"secret: EOF", "gh cancelled"),
            (1, b"secret", "gh failed"),
            (1, b"secret: i/o timeout", "gh failed"),
        ):
            failure = subprocess.CompletedProcess([], code, b"", detail)
            with self.assertRaisesRegex(pr.Error, f"^test: {reason}$") as caught:
                pr.decode(failure, "test", False)
            self.assertNotIsInstance(caught.exception, pr.TransportError)

    def test_timeout_reaps_child(self):
        with patch("subprocess.Popen", wraps=subprocess.Popen) as spawn:
            # Substitute an offline process and retain its handle after timeout.
            original = spawn._mock_wraps
            children = []

            def hang(*args, **kwargs):
                children.append(original(["sleep", "5"], **kwargs))
                return children[-1]

            spawn.side_effect = hang
            with self.assertRaisesRegex(pr.RequestTimeout, "timeout"):
                pr.api("a/b", "pulls", timeout=0.05)
            self.assertIsNotNone(children[0].returncode)
