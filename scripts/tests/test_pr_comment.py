import io
import runpy
import tempfile
import unittest
from pathlib import Path
from unittest.mock import call, mock_open, patch

from pr_tools.common import Error

PR = {"number": 42, "user": {"login": "alice"}}
URL = "https://github.com/org/repo/pull/42#issuecomment-123"


class CommentTest(unittest.TestCase):
    def invoke(
        self,
        data,
        responses,
        filename="-",
        *options,
        history=None,
        numbers=("42",),
        flag="-f",
    ):
        script = Path(__file__).resolve().parent.parent / "pr-comment.py"
        source = [flag, filename] if flag else []
        histories = history if isinstance(history, list) else [history or {}]
        with (
            patch("pr_tools.common.repository", return_value="org/repo"),
            patch("pr_tools.duplicates.recent", side_effect=histories) as self.recent,
            patch("pr_tools.common.api", side_effect=responses) as self.api,
            patch("sys.argv", [str(script), *options, *source, *numbers]),
            patch("sys.stdin", io.TextIOWrapper(io.BytesIO(data))),
            patch("sys.stdout", new_callable=io.StringIO) as out,
            patch("sys.stderr", new_callable=io.StringIO) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(str(script), run_name="__main__")
        self.assertNotIn("private", err.getvalue())
        if "--send" in options:
            self.assertNotIn("private", out.getvalue())
        self.err = err.getvalue()
        self.out = out.getvalue()
        return result.exception.code

    def test_sources(self):
        template = "谢谢 {{author}}\r\n{{author}} **private** {{other}} $(echo hi)\n"
        data = template.encode()
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "reply.md"
            path.write_bytes(data)
            for source in ("-", str(path)):
                stdin = data if source == "-" else b""
                self.assertEqual(self.invoke(stdin, [PR], source), 0)
                self.assertEqual(self.out, template.replace("{{author}}", "@alice"))
                self.assertIn("org/repo #42: preview only", self.err)
                self.assertIn("Use --send [--no-check] to post.", self.err)
                self.recent.assert_not_called()
                self.api.assert_called_once_with("org/repo", "pulls/42")

                with patch(
                    "builtins.open", side_effect=AssertionError("unexpected prompt")
                ):
                    result = self.invoke(
                        stdin, [PR, {"html_url": URL}], source, "--send", "--yes"
                    )
                self.assertEqual(result, 0)
                self.assertEqual((self.out, self.err), (URL + "\n", ""))
                self.assertEqual(
                    self.api.call_args_list,
                    [
                        call("org/repo", "pulls/42"),
                        call(
                            "org/repo",
                            "issues/42/comments",
                            method="POST",
                            data={"body": template.replace("{{author}}", "@alice")},
                        ),
                    ],
                )

    def test_batch(self):
        bob = {"number": 43, "user": {"login": "bob"}}
        ids = ("42", "43", "42")
        body = b"Hi {{author}}"
        self.assertEqual(self.invoke(body, [PR, bob], numbers=ids, flag="--file"), 0)
        self.assertEqual(
            self.out,
            "--- org/repo #42 ---\nHi @alice\n" "--- org/repo #43 ---\nHi @bob\n",
        )
        self.recent.assert_not_called()
        history = [{URL: "Hi @alice"}, {}]
        self.assertEqual(
            self.invoke(body, [PR, bob], "-", "--check", numbers=ids, history=history),
            3,
        )
        self.assertIn("[DUPLICATE] org/repo #42", self.err)
        self.assertIn("[NO DUPLICATE] org/repo #43", self.out)
        self.assertEqual(
            self.recent.call_args_list, [call("org/repo", 42), call("org/repo", 43)]
        )
        url = URL.replace("/42#", "/43#")
        replies = [PR, bob, {"html_url": url}]
        self.assertEqual(
            self.invoke(
                body, replies, "-", "--send", "--yes", numbers=ids, history=history
            ),
            0,
        )
        self.assertEqual(self.out, url + "\n")
        self.assertIn("#42: warning", self.err)
        self.assertEqual(
            self.api.call_args,
            call(
                "org/repo",
                "issues/43/comments",
                method="POST",
                data={"body": "Hi @bob"},
            ),
        )

    def test_batch_cancel(self):
        replies = [PR, {"html_url": URL}, {"number": 43}]
        with patch("builtins.open", mock_open()) as tty:
            tty.return_value.readline.side_effect = ["yes\n", "no\n"]
            status = self.invoke(
                b"hello",
                replies,
                "-",
                "--send",
                "--no-check",
                numbers=("42", "43", "44"),
            )
        self.assertEqual(status, 1)
        self.assertEqual(self.out, URL + "\n")
        self.assertIn("#43 confirm comment", self.err)
        self.assertEqual(self.api.call_count, 3)

    def test_invalid_arguments_before_post(self):
        for args in (dict(numbers=()), dict(numbers=("42", "0")), dict(flag=None)):
            self.assertEqual(self.invoke(b"hi", [], "-", "--send", "--yes", **args), 2)
            self.api.assert_not_called()

    def test_duplicate_blocks_all_modes_before_prompt(self):
        for flags in (
            ("--check",),
            ("--send",),
            ("--send", "--yes"),
            ("--send", "--check"),
            ("--check", "--send", "--yes"),
        ):
            with patch("builtins.open") as tty:
                status = self.invoke(
                    b"Hi {{author}}", [PR], "-", *flags, history={URL: "Hi @alice"}
                )
            tty.assert_not_called()
            self.assertEqual(status, 0 if "--send" in flags else 3)
            if "--send" in flags:
                self.assertIn("warning: skipping duplicate", self.err)
            self.assertIn(URL, self.err)
            self.assertIn("100.00%", self.err)
            self.assertEqual(self.out, "")
            self.api.assert_called_once_with("org/repo", "pulls/42")

    def test_content_duplicate(self):
        text = "Keep the heading HUNKS SUMMARY. " * 5
        mail = "Subject: Patch help\nHi everyone,\n" + text
        history = {
            URL: "<details>\n<summary>Instructions</summary>\n" + text + "\n</details>"
        }
        for flags, expected in [(("--check",), 3), (("--send", "--yes"), 0)]:
            status = self.invoke(mail.encode(), [PR], "-", *flags, history=history)
            self.assertEqual(status, expected)
            self.api.assert_called_once_with("org/repo", "pulls/42")
            if "--check" in flags:
                self.assertEqual(self.err.splitlines()[0], "[DUPLICATE] org/repo #42")
                self.assertIn("  Raw similarity:     ", self.err)
                self.assertIn("  Content similarity: 100.00%", self.err)
                self.assertIn("  Threshold:          80.00%", self.err)
                self.assertIn("  Existing comment:   " + URL, self.err)

    def test_send_with_explicit_check(self):
        for flags in ((), ("--yes",)):
            with patch("builtins.open", mock_open(read_data="yes\n")) as tty:
                status = self.invoke(
                    b"hi", [PR, {"html_url": URL}], "-", "--send", "--check", *flags
                )
            self.assertEqual(status, 0)
            self.assertEqual(tty.called, "--yes" not in flags)
            self.recent.assert_called_once_with("org/repo", 42)
            self.assertEqual((self.out, self.err), (URL + "\n", ""))

    def test_no_check(self):
        for flags in ((), ("--check",), ("--send", "--check")):
            self.assertEqual(self.invoke(b"hi", [], "-", "--no-check", *flags), 2)
            self.api.assert_not_called()
        with patch("builtins.open", mock_open(read_data="no\n")):
            self.assertEqual(self.invoke(b"hi", [PR], "-", "--send", "--no-check"), 1)
        self.assertIn("cancelled", self.err)
        self.recent.assert_not_called()
        self.api.assert_called_once_with("org/repo", "pulls/42")
        with patch("builtins.open") as tty:
            status = self.invoke(
                b"hi",
                [PR, {"html_url": URL}],
                "-",
                "--send",
                "--no-check",
                "--yes",
                history={URL: "hi"},
            )
        tty.assert_not_called()
        self.recent.assert_not_called()
        self.assertEqual(status, 0)
        self.assertEqual(self.out, URL + "\n")
        self.assertEqual(
            self.api.call_args,
            call("org/repo", "issues/42/comments", method="POST", data={"body": "hi"}),
        )

    def test_check(self):
        for length, expected in ((13, 3), (12, 0)):
            status = self.invoke(
                b"a" * length,
                [PR],
                "-",
                "--check",
                history={URL: "a" * (length - 1) + "b"},
            )
            self.assertEqual(status, expected)
        text = "Please review the translation. " * 20
        for other in (text, text + "2.99.0"):
            status = self.invoke(
                (text + "2.98.0").encode(), [PR], "-", "--check", history={URL: other}
            )
            self.assertEqual(status, 0)
            self.assertIn("[NO DUPLICATE] org/repo #42", self.out)
            self.assertIn("Comments checked:   1", self.out)
            self.assertIn("Excluded:", self.out)
            self.assertIn("Raw similarity:", self.out)
            self.assertIn("Content similarity:", self.out)
        self.assertEqual(self.invoke(b"hello", [PR], "-", "--check"), 0)
        self.assertIn("Comments checked:   0", self.out)
        self.assertIn("No prior comments by this account", self.out)
        self.api.assert_called_once_with("org/repo", "pulls/42")
        self.assertEqual(
            self.invoke(
                b"hello", [PR], "-", "--send", "--yes", history=Error("timeout")
            ),
            1,
        )
        self.assertIn("check duplicates", self.err)
        self.api.assert_called_once_with("org/repo", "pulls/42")

    def test_confirm(self):
        for answer in ("y\n", "YES\n"):
            tty = mock_open(read_data=answer)
            with patch("builtins.open", tty):
                status = self.invoke(
                    b"private Hi {{author}}", [PR, {"html_url": URL}], "-", "--send"
                )
            self.assertEqual(status, 0)
            prompt = "".join(c.args[0] for c in tty().write.call_args_list)
            self.assertEqual(
                prompt, "private Hi @alice\nPost this comment to org/repo #42? [y/N] "
            )
            self.assertEqual((self.out, self.err), (URL + "\n", ""))
            self.assertEqual(self.api.call_count, 2)
            self.assertEqual(
                self.api.call_args.kwargs["data"], {"body": "private Hi @alice"}
            )

    def test_cancel(self):
        for answer in ("", "\n", "no\n", "maybe\n"):
            with patch("builtins.open", mock_open(read_data=answer)):
                self.assertEqual(self.invoke(b"private", [PR], "-", "--send"), 1)
            self.api.assert_called_once_with("org/repo", "pulls/42")
            self.assertEqual(self.out, "")
            self.assertEqual(
                self.err, "org/repo #42 confirm comment: cancelled, no comment posted\n"
            )
        for exc, code, reason in (
            (
                OSError(),
                1,
                "cannot confirm on terminal. Use --send --yes for unattended posting.",
            ),
            (KeyboardInterrupt(), 130, "interrupted"),
        ):
            with patch("builtins.open", side_effect=exc):
                self.assertEqual(self.invoke(b"private", [PR], "-", "--send"), code)
            self.api.assert_called_once_with("org/repo", "pulls/42")
            self.assertEqual(self.out, "")
            self.assertEqual(self.err, f"org/repo #42 confirm comment: {reason}\n")

    def test_abbreviated_send_is_rejected(self):
        self.assertEqual(self.invoke(b"hello", [], "-", "--yes"), 2)
        self.api.assert_not_called()
        self.assertEqual(self.invoke(b"hello", [PR], "-", "--s"), 2)
        self.api.assert_not_called()

    def test_reject(self):
        for data in (b"", b" \n", b"\xff"):
            self.assertEqual(self.invoke(data, []), 1)
            self.api.assert_not_called()
        self.assertEqual(self.invoke(b"", [], "/dev/null/nonexistent"), 1)
        self.api.assert_not_called()
        for pr in ({"number": 42}, Error("not found"), {"number": 1}):
            self.assertEqual(self.invoke(b"{{author}}", [pr]), 1)
            self.api.assert_called_once_with("org/repo", "pulls/42")

    def test_uncertain(self):
        for response in (
            Error("timeout"),
            KeyboardInterrupt(),
            RuntimeError("private"),
            {"html_url": URL + "?private"},
        ):
            status = self.invoke(
                b"private", [{"number": 42}, response], "-", "--send", "--yes"
            )
            self.assertEqual(
                status, 130 if isinstance(response, KeyboardInterrupt) else 1
            )
            self.assertEqual(self.api.call_count, 2)
            self.assertIn("org/repo #42 POST unconfirmed, check the PR", self.err)
            self.assertEqual(self.out, "")
