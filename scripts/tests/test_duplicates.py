import unittest
from unittest.mock import patch

from pr_tools.common import Error
from pr_tools.duplicates import compare, content, normalize, recent


def node(i, mine=True):
    return dict(
        viewerDidAuthor=mine,
        body=str(i),
        url=f"https://github.com/org/repo/pull/42#issuecomment-{i}",
    )


def page(nodes, cursor=None):
    info = dict(hasPreviousPage=cursor is not None, startCursor=cursor)
    comments = dict(nodes=nodes, pageInfo=info)
    return {"repository": {"pullRequest": {"comments": comments}}}


class DuplicateTest(unittest.TestCase):
    def test_similarity(self):
        self.assertEqual(compare("ＧＩＴ  中文\n", "git 中文").score, 1)
        self.assertEqual(compare("好", "好").score, 1)
        self.assertEqual(compare("好", "好的").score, 0)
        # Nine occurrences each, eight shared and ten in the union.
        self.assertEqual(compare("a" * 13, "a" * 12 + "b").score, 0.8)
        self.assertLess(compare("a" * 12, "a" * 11 + "b").score, 0.8)
        self.assertEqual(compare("你好，世界！", "hello world").score, 0)

    def test_content(self):
        body = "Please check the interactive patch help. " * 4
        mail = (
            "Subject: Git 2.98.0\nCc: team\nHi everyone,\n### Fix\n"
            + body
            + "417b181f99"
        )
        pr = (
            "Hi @alice, thanks for updating the translation!\n<details>\n"
            "<summary>Git 2.98.0</summary>\n"
            + body
            + "[417b181f99](https://github.com/git/git/commit/417b181f99)\n</details>"
        )
        result = compare(mail, pr)
        self.assertLess(result.raw, 0.8)
        self.assertEqual(result.content, 1)
        self.assertIsNone(result.excluded)
        self.assertEqual(
            compare(mail, pr.replace("2.98", "2.99")).excluded, "different versions"
        )
        self.assertEqual(compare(mail, pr + "\nend").excluded, "excerpt")
        self.assertLess(
            compare(mail, pr.replace(body, "Different content. " * 10)).score, 0.8
        )
        self.assertIsNone(compare("### A\nThanks", "### B\nThanks").content)

    def test_code(self):
        for fence in ("~~~", "\x60" * 3):
            code = f"{fence}md\n### Keep\n<details>\n[abcdef1](https://example.org)\n{fence}"
            self.assertEqual(content(code + "\n### Drop"), normalize(code))

    def test_exclusions(self):
        text = "请检查翻译中的占位符。" * 50
        for a, b, reason in [
            (text, text + " thanks", "excerpt"),
            (text + " Git 2.98.0", text + " Git 2.99.0", "different versions"),
            (text + " v2.98.0-rc1", text + " v2.98.0-rc2", "different versions"),
        ]:
            for pair in ((a, b), (b, a)):
                result = compare(*pair)
                self.assertGreater(result.score, 0.8)
                self.assertEqual(result.excluded, reason)

    @patch("pr_tools.duplicates.graphql")
    def test_pages(self, query):
        query.side_effect = [
            page([node(5), node(6, False)], "older"),
            page([node(1), node(2), node(3, False), node(4)], "stop"),
        ]
        self.assertEqual(list(recent("org/repo", 42).values()), ["5", "4", "2"])
        self.assertEqual(
            [c.args[1]["before"] for c in query.call_args_list], [None, "older"]
        )

    @patch("pr_tools.duplicates.graphql")
    def test_short_history(self, query):
        query.side_effect = [page([]), page([node(1, False), node(2)])]
        self.assertEqual(recent("org/repo", 42), {})
        self.assertEqual(list(recent("org/repo", 42).values()), ["2"])

    @patch("pr_tools.duplicates.graphql")
    def test_invalid_history(self, query):
        for data in (
            {},
            page([{}]),
            page([dict(node(1), body=None)]),
            page([dict(node(1), url="invalid")]),
            page([node(1, False)], "same"),
        ):
            query.return_value = data
            with self.assertRaises(Error):
                recent("org/repo", 42)

    @patch("pr_tools.common.request", return_value={"data": page([]), "errors": [{}]})
    def test_partial_graphql_response(self, request):
        with self.assertRaises(Error):
            recent("org/repo", 42)
