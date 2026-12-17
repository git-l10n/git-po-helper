import unittest
from unittest.mock import patch

from pr_common import Error
from pr_duplicates import compare, recent


def node(i, mine=True):
    return dict(viewerDidAuthor=mine, body=str(i),
                url=f"https://github.com/org/repo/pull/42#issuecomment-{i}")


def page(nodes, cursor=None):
    info = dict(hasPreviousPage=cursor is not None, startCursor=cursor)
    comments = dict(nodes=nodes, pageInfo=info)
    return {"repository": {"pullRequest": {"comments": comments}}}


class DuplicateTest(unittest.TestCase):
    def test_similarity(self):
        self.assertEqual(compare("ＧＩＴ  中文\n", "git 中文"), (1, None))
        self.assertEqual(compare("好", "好"), (1, None))
        self.assertEqual(compare("好", "好的")[0], 0)
        # Nine occurrences each, eight shared and ten in the union.
        self.assertEqual(compare("a"*13, "a"*12+"b"), (0.8, None))
        self.assertLess(compare("a"*12, "a"*11+"b")[0], 0.8)
        self.assertEqual(compare("你好，世界！", "hello world")[0], 0)

    def test_exclusions(self):
        text = "请检查翻译中的占位符。" * 50
        for a, b, reason in [(text, text + " thanks", "excerpt"),
                             (text + " Git 2.98.0", text + " Git 2.99.0", "different versions"),
                             (text + " v2.98.0-rc1", text + " v2.98.0-rc2", "different versions")]:
            for pair in ((a, b), (b, a)):
                score, excluded = compare(*pair)
                self.assertGreater(score, 0.8)
                self.assertEqual(excluded, reason)

    @patch("pr_duplicates.graphql")
    def test_pages(self, query):
        query.side_effect = [page([node(5), node(6, False)], "older"),
                             page([node(1), node(2), node(3, False), node(4)], "stop")]
        self.assertEqual(list(recent("org/repo", 42).values()), ["5", "4", "2"])
        self.assertEqual([c.args[1]["before"] for c in query.call_args_list], [None, "older"])

    @patch("pr_duplicates.graphql")
    def test_short_history(self, query):
        query.side_effect = [page([]), page([node(1, False), node(2)])]
        self.assertEqual(recent("org/repo", 42), {})
        self.assertEqual(list(recent("org/repo", 42).values()), ["2"])

    @patch("pr_duplicates.graphql")
    def test_invalid_history(self, query):
        for data in ({}, page([{}]), page([dict(node(1), body=None)]),
                     page([dict(node(1), url="invalid")]), page([node(1, False)], "same")):
            query.return_value = data
            with self.assertRaises(Error):
                recent("org/repo", 42)

    @patch("pr_common.request", return_value={"data": page([]), "errors": [{}]})
    def test_partial_graphql_response(self, request):
        with self.assertRaises(Error):
            recent("org/repo", 42)
