"""Check the frozen labels against independent synthetic observations."""

import json
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parent
BASE = json.loads((ROOT / "baseline.json").read_bytes())
TARGET = json.loads((ROOT / "targets.json").read_bytes())
MISMATCH = "17:c-format:argument-mismatch:1:%s:%d"
OBSERVED = {
    "valid": (0, "pass", []),
    "invalid": (1, "reject", [(MISMATCH, "error", ["native", "go"])]),
    "legacy": (1, "pass", [(MISMATCH, "error", ["go"])]),
    "missing": (2, "missing", [("gettext-unavailable", "failure", ["native"])]),
    "warning": (0, "pass", [("16:c-format:unknown-directive:msgid:%Q", "warning", ["go"])]),
}


def check_labels(labels, base=BASE):
    if set(labels["cases"]) != set(OBSERVED) or set(base["cases"]) != set(OBSERVED):
        raise ValueError("incomplete case inventory")
    if base.get("helper") != "0cd118fa3031f347493b2ac652f034bc16fd39ff":
        raise ValueError("wrong baseline helper")
    args = ["check-po", "--policy=generic", "--no-check-filter", "--pot-file=no"]
    if (labels.get("project"), labels.get("min_gettext_version"), labels.get("msgfmt"),
            labels.get("args")) != ("demo", "0.14", "0.21", args):
        raise ValueError("wrong invocation")
    if labels.get("no_go_format_check") is not False or labels.get("post_update_sha256", "") is not None:
        raise ValueError("wrong check or update metadata")
    for name, case in labels["cases"].items():
        old = base["cases"][name]
        status, native, findings = OBSERVED[name]
        path = ("valid" if name == "missing" else name) + "/fr.po"
        if case["path"] != path or not (ROOT / path).read_bytes():
            raise ValueError(f"{name}: wrong input")
        if not base["details"][native] or old["native"] != native:
            raise ValueError(f"{name}: missing native evidence")
        if old["exit"] != (0 if name == "legacy" else status):
            raise ValueError(f"{name}: unexpected baseline")
        actual = [(f["id"], f["severity"], f["sources"]) for f in case["findings"]]
        if (case["exit"], case["native"], actual) != OBSERVED[name]:
            raise ValueError(f"{name}: unexpected target")


class Labels(unittest.TestCase):
    def test_observations(self):
        check_labels(TARGET)

    def test_bad_labels(self):
        with self.assertRaises(ValueError):
            check_labels(TARGET, {k: v for k, v in BASE.items() if k != "helper"})
        cases = TARGET["cases"]
        missing = {k: v for k, v in cases.items() if k != "legacy"}
        quiet = dict(cases, warning=dict(cases["warning"], findings=[]))
        for changes in (dict(msgfmt=None), dict(args=[]), dict(cases=missing), dict(cases=quiet)):
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                check_labels(dict(TARGET, **changes))


if __name__ == "__main__":
    unittest.main()
