import json
from pathlib import Path
import unittest

from semantic.validate import validate


class SemanticTests(unittest.TestCase):
    def setUp(self):
        path = Path(__file__).with_name("semantic") / "cases.jsonl"
        self.lines = path.read_text(encoding="utf-8").splitlines()

    def test_valid_labels(self):
        counts = validate(self.lines)
        self.assertEqual(len(counts), 9)
        self.assertEqual(sum(counts.values()), len(self.lines))

    def test_invalid_labels(self):
        case = json.loads(self.lines[0])
        invalid = [("duplicate id", self.lines + self.lines[:1]),
                   ("missing labels", []),
                   ("nonempty reason", [json.dumps(dict(case, reason=" "))]),
                   ("unknown label", [json.dumps(dict(case, verdict="ok"))])]
        for message, lines in invalid:
            with self.subTest(message=message), self.assertRaisesRegex(ValueError, message):
                validate(lines)
