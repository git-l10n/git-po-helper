import io
import runpy
import tempfile
import unittest
from pathlib import Path
from unittest.mock import call, patch

from pr_common import Error


PR = {"number": 42, "user": {"login": "alice"}}
URL = "https://github.com/org/repo/pull/42#issuecomment-123"


class CommentTest(unittest.TestCase):
    def invoke(self, data, responses, filename="-"):
        script = Path(__file__).with_name("pr-comment.py")
        with (patch("pr_common.repository", return_value="org/repo"),
              patch("pr_common.api", side_effect=responses) as self.api,
              patch("sys.argv", [str(script), "42", filename]),
              patch("sys.stdin", io.TextIOWrapper(io.BytesIO(data))),
              patch("sys.stdout", new_callable=io.StringIO) as out,
              patch("sys.stderr", new_callable=io.StringIO) as err,
              self.assertRaises(SystemExit) as result):
            runpy.run_path(str(script), run_name="__main__")
        self.assertNotIn("private", out.getvalue() + err.getvalue())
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
                result = self.invoke(data if source == "-" else b"", [PR, {"html_url": URL}], source)
                self.assertEqual(result, 0)
                self.assertEqual((self.out, self.err), (URL + "\n", ""))
                self.assertEqual(self.api.call_args_list, [
                    call("org/repo", "pulls/42"),
                    call("org/repo", "issues/42/comments", method="POST",
                         data={"body": template.replace("{{author}}", "@alice")})])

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
        for response in (Error("timeout"), KeyboardInterrupt(), RuntimeError("private"),
                         {"html_url": URL + "?private"}):
            status = self.invoke(b"private", [{"number": 42}, response])
            self.assertEqual(status, 130 if isinstance(response, KeyboardInterrupt) else 1)
            self.assertEqual(self.api.call_count, 2)
            self.assertIn("org/repo #42 POST unconfirmed, check the PR", self.err)
            self.assertEqual(self.out, "")
