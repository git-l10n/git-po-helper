import io
import runpy
import unittest
from pathlib import Path
from unittest.mock import call, patch

from pr_tools.common import Error


class ListTest(unittest.TestCase):
    def invoke(self, pages, *args):
        script = Path(__file__).resolve().parent.parent / "pr-list.py"
        with (
            patch("pr_tools.common.repository", return_value="org/repo"),
            patch("pr_tools.common.api", side_effect=pages) as api,
            patch("sys.argv", [str(script), *args]),
            patch("sys.stdout", new_callable=io.StringIO) as out,
            patch("sys.stderr", new_callable=io.StringIO) as err,
            self.assertRaises(SystemExit) as result,
        ):
            runpy.run_path(str(script), run_name="__main__")
        self.assertEqual(
            api.call_args_list,
            [
                call("org/repo", f"pulls?state=open&per_page=100&page={i}")
                for i in range(1, len(pages) + 1)
            ],
        )
        return result.exception.code, out.getvalue(), err.getvalue()

    def test_pages(self):
        numbers = range(101, 0, -1)
        pulls = [
            {
                "number": n,
                "title": f"中文 {n}",
                "draft": n == 1,
                "base": {"ref": "next" if n == 2 else "master"},
            }
            for n in numbers
        ]
        pages = [pulls[:100], pulls[100:]]
        self.assertEqual(
            self.invoke(pages), (0, "".join(f"{n}\t中文 {n}\n" for n in numbers), "")
        )
        self.assertEqual(
            self.invoke(pages, "-q"), (0, "".join(f"{n}\n" for n in numbers), "")
        )

    def test_empty_and_failure(self):
        for args in [(), ("-q",)]:
            self.assertEqual(self.invoke([[]], *args), (0, "", ""))
            for failure in [Error("org/repo GET pulls: timeout"), [{}], {}]:
                status, out, err = self.invoke(
                    [[{"number": 1, "title": "test"}] * 100, failure], *args
                )
                self.assertEqual((status, out), (1, ""))
                self.assertIn("org/repo", err)
