"""Compare rendered PR comments against the viewer's recent history."""

import re
import unicodedata
from collections import Counter

from pr_common import Error, graphql

THRESHOLD = 0.8
VERSION = re.compile(r"(?<![0-9.])v?([0-9]+(?:\.[0-9]+)+(?:-rc[0-9]+)?)(?![0-9])")
QUERY = """
query($owner:String!, $name:String!, $number:Int!, $before:String) {
  repository(owner:$owner, name:$name) {
    pullRequest(number:$number) {
      comments(last:50, before:$before) {
        pageInfo { hasPreviousPage startCursor }
        nodes { viewerDidAuthor body url }
      }
    }
  }
}
"""


def normalize(text):
    return " ".join(unicodedata.normalize("NFKC", text).casefold().split())


def grams(text):
    return Counter(text[i:i+5] for i in range(len(text) - 4))


def compare(a, b):
    """Return the weighted Jaccard score and any reason to exclude a match."""
    a, b = normalize(a), normalize(b)
    if a == b:
        return 1.0, None
    if min(len(a), len(b)) < 5:
        return 0.0, "short text"
    x, y = grams(a), grams(b)
    score = (x & y).total() / (x | y).total()
    if a in b or b in a:
        return score, "excerpt"
    if set(VERSION.findall(a)) != set(VERSION.findall(b)):
        return score, "different versions"
    return score, None


def comment_url(repo, number, url):
    prefix = re.escape(f"https://github.com/{repo}/pull/{number}#issuecomment-")
    if not isinstance(url, str) or not re.fullmatch(prefix + "[0-9]+", url, re.I | re.A):
        raise Error("invalid comment URL")
    return url


def recent(repo, number):
    owner, name = repo.split("/")
    variables = dict(owner=owner, name=name, number=number, before=None)
    cursors = set()
    comments = {}
    while True:
        data = graphql(QUERY, variables.copy())
        try:
            page = data["repository"]["pullRequest"]["comments"]
            info, nodes = page["pageInfo"], page["nodes"]
            if not isinstance(nodes, list) or type(info["hasPreviousPage"]) is not bool:
                raise ValueError
            for node in reversed(nodes):
                if type(node["viewerDidAuthor"]) is not bool:
                    raise ValueError
                if node["viewerDidAuthor"]:
                    if not isinstance(node["body"], str):
                        raise ValueError
                    comments[comment_url(repo, number, node["url"])] = node["body"]
                    if len(comments) == 3:
                        return comments
            if not info["hasPreviousPage"]:
                return comments
            cursor = info["startCursor"]
            if not nodes or not isinstance(cursor, str) or not cursor or cursor in cursors:
                raise ValueError
            cursors.add(cursor)
            variables["before"] = cursor
        except (KeyError, TypeError, ValueError):
            raise Error("incomplete comment history") from None
