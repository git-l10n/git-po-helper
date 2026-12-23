import json
from pathlib import Path
import unittest

from score import score


ERROR = {"id": "mismatch", "severity": "error"}
WARNING = {"id": "unknown-directive", "severity": "warning"}
GAP = {"id": "version-gap", "severity": "warning"}


def report(*findings, **changes):
    case = dict({"path": "po/fr.po", "findings": findings}, **changes)
    return {"cases": {"demo": case}}


class ScoreTest(unittest.TestCase):
    def test_fixtures(self):
        target = json.loads(Path(__file__).with_name("targets.json").read_bytes())
        result = score(target, target)
        self.assertEqual(result["false_positives"]["total"], 3)
        self.assertEqual(result["misses"]["count"], 0)
        self.assertEqual(result["duplicates"], {"count": 0, "total": 4, "rate": 0})
        self.assertEqual(result["warnings"]["hits"], 1)

    def test_blockers(self):
        actual = report(ERROR, dict(ERROR, sources=["native"]), dict(ERROR, id="unexpected"))
        result = score(report(ERROR, dict(ERROR, id="absent")), actual)
        for key in ("false_positives", "misses"):
            self.assertEqual(result[key], {"count": 1, "total": 2, "rate": 0.5})
        self.assertEqual(result["duplicates"], {"count": 1, "total": 3, "rate": 1 / 3})

    def test_severity(self):
        for severity in ("warning", "failure"):
            changed = dict(ERROR, severity=severity)
            result = score(report(ERROR), report(changed))
            self.assertEqual(result["misses"]["count"], 1)
            self.assertEqual(result["false_positives"]["count"], int(severity == "failure"))
            self.assertEqual(result["warnings"]["extra"], int(severity == "warning"))
            self.assertEqual(score(report(ERROR), report(ERROR, changed))["duplicates"]["count"], 1)
        self.assertEqual(score(report(ERROR), report())["misses"]["rate"], 1)

    def test_warnings(self):
        actual = report(GAP, GAP, dict(WARNING, id="other"))
        result = score(report(GAP, WARNING), actual)
        self.assertEqual(result["warnings"], {"hits": 1, "missing": 1, "extra": 1, "duplicates": 1})
        self.assertEqual(result["unexpected_warnings"], [("demo", "po/fr.po", "other")])
        self.assertEqual(result["duplicates"]["count"], 1)
        self.assertEqual(score(report(), actual)["warnings"]["extra"], 2)

    def test_review(self):
        native = dict(ERROR, ambiguous=True, sources=["native"])
        result = score(report(), report(native, native))
        self.assertEqual(len(result["ambiguous"]), 2)
        for key in ("false_positives", "misses", "duplicates"):
            self.assertEqual(result[key], {"count": 0, "total": 0, "rate": None})
        self.assertEqual(score(report(ERROR), report(native))["misses"]["count"], 1)

    def test_invocation_scope(self):
        case = report(GAP)["cases"]["demo"]
        target = {"cases": {"first": case, "second": case}}
        actual = {"cases": {"first": dict(case, findings=[GAP, GAP]),
                            "second": dict(case, findings=[])}}
        result = score(target, actual)
        self.assertEqual(result["warnings"], {"hits": 1, "missing": 1, "extra": 0, "duplicates": 1})
        with self.assertRaises(ValueError):
            score(target, report(GAP))

    def test_paths(self):
        for prefix, misses in (("/tmp/run", 0), ("/tmp/run2", 1)):
            actual = report(ERROR, path=prefix + "/po/fr.po", tmp_root="/tmp/run")
            self.assertEqual(score(report(ERROR), actual)["misses"]["count"], misses)


if __name__ == "__main__":
    unittest.main()
