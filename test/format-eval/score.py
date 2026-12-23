"""Score labelled top-level format diagnostics independently of CLI exit codes."""

import argparse
from collections import Counter
import json
from pathlib import Path


def ratio(count, total):
    return {"count": count, "total": total, "rate": count / total if total else None}


def collect(report, review=None):
    blockers, warnings, displays = set(), Counter(), Counter()
    for name, case in report["cases"].items():
        path = case["path"]
        root = case.get("tmp_root")
        if root:
            path = path.removeprefix(root.rstrip("/") + "/")
        for item in case["findings"]:
            if item.get("ambiguous") or not item.get("id"):
                if review is None:
                    raise ValueError(f"{name}: unconfirmed target")
                review.append({"case": name, "path": path, "finding": item})
                continue
            key = (name, path, item["id"])
            severity = item["severity"]
            if severity == "warning":
                warnings[key] += 1
            elif severity in ("error", "failure"):
                blockers.add((*key, severity))
            else:
                raise ValueError(f"{name}: unknown severity {severity}")
            displays[key] += 1
    return blockers, warnings, displays


def score(target, observed):
    if target["cases"].keys() != observed["cases"].keys():
        raise ValueError("case inventory mismatch")
    review = []
    required, expected, _ = collect(target)
    actual, warnings, displays = collect(observed, review)
    extra = warnings.keys() - expected.keys()
    return {
        "false_positives": ratio(len(actual - required), len(actual)),
        "misses": ratio(len(required - actual), len(required)),
        "duplicates": ratio(displays.total() - len(displays), displays.total()),
        "warnings": {
            "hits": len(warnings.keys() & expected.keys()),
            "missing": len(expected.keys() - warnings.keys()),
            "extra": len(extra),
            "duplicates": warnings.total() - len(warnings),
        },
        "unexpected_warnings": sorted(extra),
        "ambiguous": review,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("observed", type=Path)
    parser.add_argument("--target", type=Path, default=Path(__file__).with_name("targets.json"))
    args = parser.parse_args()
    print(json.dumps(score(json.loads(args.target.read_bytes()),
                           json.loads(args.observed.read_bytes())), indent=2))
