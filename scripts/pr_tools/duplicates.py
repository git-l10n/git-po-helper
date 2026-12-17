"""Compare rendered PR comments against the viewer's recent history."""

import re
import unicodedata
from collections import Counter
from typing import NamedTuple

from .common import Error, graphql

THRESHOLD = 0.8
MIN_CONTENT = 100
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
    return Counter(text[i : i + 5] for i in range(len(text) - 4))


def content(text):
    """Remove presentation differences outside fenced code blocks."""
    lines = []
    opening = True
    fence = None
    for line in text.splitlines():
        if fence:
            lines.append(line)
            if fence.fullmatch(line):
                fence = None
            continue
        stripped = line.strip()
        if opening:
            if not stripped or re.match(r"^(subject|cc):", stripped, re.I):
                continue
            opening = False
            if re.fullmatch(
                r"hi (everyone|@[\w-]+)[,!]( thanks for updating the translation!)?",
                stripped,
                re.I,
            ):
                continue
        marker = re.match(r"^ {0,3}(`{3,}|~{3,})", line)
        if marker:
            token = marker[1]
            fence = re.compile(r" {0,3}" + token + token[0] + r"*\s*")
        elif not line.startswith(("    ", "\t")):
            if re.match(r"^#{1,6}\s", stripped):
                continue
            line = re.sub(r"<summary>.*?</summary>|</?details>", "", line, flags=re.I)
            line = re.sub(
                r"\[([0-9a-f]{7,40})\]\(https?://[^)\s]+\)", r"\1", line, flags=re.I
            )
        lines.append(line)
    return normalize("\n".join(lines))


def similarity(a, b):
    if a == b:
        return 1.0
    if min(len(a), len(b)) < 5:
        return 0.0
    x, y = grams(a), grams(b)
    return (x & y).total() / (x | y).total()


class Comparison(NamedTuple):
    raw: float
    content: float | None
    excluded: str | None

    @property
    def score(self):
        return max(self.raw, self.content or 0.0)


def compare(left, right):
    a, b = normalize(left), normalize(right)
    excluded = None
    if a != b and (a in b or b in a):
        excluded = "excerpt"
    elif set(VERSION.findall(a)) != set(VERSION.findall(b)):
        excluded = "different versions"
    x, y = content(left), content(right)
    cleaned = None
    if min(len(x), len(y)) >= MIN_CONTENT:
        cleaned = similarity(x, y)
        if a != b and not excluded and x != y and (x in y or y in x):
            excluded = "excerpt"
    return Comparison(similarity(a, b), cleaned, excluded)


def comment_url(repo, number, url):
    prefix = re.escape(f"https://github.com/{repo}/pull/{number}#issuecomment-")
    if not isinstance(url, str) or not re.fullmatch(
        prefix + "[0-9]+", url, re.I | re.A
    ):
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
            if (
                not nodes
                or not isinstance(cursor, str)
                or not cursor
                or cursor in cursors
            ):
                raise ValueError
            cursors.add(cursor)
            variables["before"] = cursor
        except (KeyError, TypeError, ValueError):
            raise Error("incomplete comment history") from None
