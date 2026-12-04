"""Check the schema and coverage of the human-reviewed semantic examples."""

import argparse
from collections import Counter
from itertools import product
import json
from pathlib import Path


PHENOMENA = ("quantity", "negation", "relation")
VERDICTS = ("error", "valid", "uncertain")
FIELDS = ("id", "locale", "msgid", "msgstr", "phenomenon", "verdict", "reason")


def validate(lines):
    counts = Counter()
    ids = set()
    for number, line in enumerate(lines, 1):
        try:
            case = json.loads(line)
        except ValueError as exc:
            raise ValueError(f"line {number}: {exc}") from exc
        if not isinstance(case, dict):
            raise ValueError(f"line {number}: expected a JSON object")
        for field in FIELDS:
            value = case.get(field)
            if not isinstance(value, str) or not value.strip():
                raise ValueError(f"line {number}: expected nonempty {field}")
        if case["id"] in ids:
            raise ValueError(f"line {number}: duplicate id {case['id']}")
        ids.add(case["id"])
        pair = case["phenomenon"], case["verdict"]
        if pair[0] not in PHENOMENA or pair[1] not in VERDICTS:
            raise ValueError(f"line {number}: unknown label {pair}")
        counts[pair] += 1
    missing = set(product(PHENOMENA, VERDICTS)).difference(counts)
    if missing:
        raise ValueError(f"missing labels: {sorted(missing)}")
    return counts


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cases", type=Path, nargs="?",
                        default=Path(__file__).with_name("cases.jsonl"))
    args = parser.parse_args()
    try:
        with args.cases.open(encoding="utf-8") as lines:
            counts = validate(lines)
    except (OSError, ValueError) as exc:
        parser.exit(1, f"{args.cases}: {exc}\n")
    for verdict in VERDICTS:
        print(verdict, sum(counts[phenomenon, verdict] for phenomenon in PHENOMENA))
