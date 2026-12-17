"""Replay the frozen false-negative cohort and independent zh_TW controls."""

import argparse
import csv
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

from replay import checked_sections, verify
from score import diagnostic_messages, evaluate


def replay_fields(binary, snapshot, output, env, writer, legacy=False):
    reviews = Path(__file__).parent / "reviews"
    with (reviews / "combined.tsv").open(encoding="utf-8") as stream:
        missed = [row for row in csv.DictReader(stream, delimiter="\t") if row["default"] == "FN"]
    annotations = {}
    for family in sorted({row["family"] for row in missed}):
        for case in json.loads((reviews / (family + ".cases.json")).read_text(encoding="utf-8")):
            if case["id"] in annotations:
                raise ValueError(f"duplicate annotation: {case['id']}")
            annotations[case["id"]] = (family, case)
    if len({row["id"] for row in missed}) != 36 or len(missed) != 36:
        raise ValueError("expected 36 distinct fields in the historical ledger")
    cases = [annotations[row["id"]][1] for row in missed]
    result = evaluate(cases, snapshot, output, [("baseline", binary)], env, checked_sections,
                      ("baseline",) if legacy else ())
    (output / "fields.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    for row, case in zip(missed, cases):
        family = annotations[row["id"]][0]
        identity = (family, case["locale"], case["catalog"], case["field"], case["error_type"],
                    "injected" if "replacement" in case else "real")
        if case["truth"] != "error" or identity != tuple(row[k] for k in ("family", "locale", "catalog", "field", "error_type", "input")):
            raise ValueError(f"changed field identity: {row['id']}")
        outcome = result["cases"][row["id"]]["runs"]["baseline"]["outcome"]
        writer.writerow([row["id"], *identity, row["default"], outcome])


def replay_controls(binary, snapshot, output, env, legacy=False):
    controls = [
        ("action", "Run git worktree add --orphan", "執行 git worktree add --orphan",
         "add", "ajouter", 'git worktree action: expected "add", found "ajouter"'),
        ("flag", "Run git cat-file -e", "執行 git cat-file -e",
         "-e", "-z", 'git short option or separator: expected "-e", found "-z"'),
        ("peel", "Could not parse HEAD^{tree}", "無法解析 HEAD^{tree}",
         "tree", "arbre", 'revision: expected "^{tree}", found "^{arbre}"'),
    ]
    header = (snapshot / "fixed/po/zh_TW.po").read_text(encoding="utf-8").split("\n\n", 1)[0]
    outcomes = {}
    for key, source, good, literal, typo, diagnostic in controls:
        for variant, translation in (("valid", good), ("error", good.replace(literal, typo))):
            name = f"zh_TW-{key}-{variant}"
            directory = output / name
            directory.mkdir()
            po = directory / "zh_TW.po"
            po.write_text(header + "\n\n" + f'msgid "{source}"\nmsgstr "{translation}"\n', encoding="utf-8")
            run = subprocess.run([binary, "check-po", "--pot-file=no", "--no-check-filter",
                                  "--report-typos=error", po], cwd=directory, env=env,
                                 stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            (directory / "check.log").write_bytes(run.stdout)
            pattern = checked_sections(run, name, po, legacy=legacy)["pattern"]
            messages, verified = diagnostic_messages({"msgid": source, "msgstr": [translation]}, pattern)
            if not verified or messages not in ([], [diagnostic]) or bool(run.returncode) != bool(messages):
                raise ValueError(f"{name}: unexpected check output, see {directory}")
            outcomes[name] = {"exit": run.returncode, "legacy_exit_code": legacy, "findings": messages,
                              "outcome": ("TP" if messages else "FN") if variant == "error"
                              else ("FP" if messages else "TN")}
    (output / "controls.json").write_text(json.dumps(outcomes, indent=2) + "\n", encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--legacy-exit-code", action="store_true",
                        help="verify historical exit 255 for this binary")
    for argument in ("binary", "snapshot", "output"):
        parser.add_argument(argument, type=Path)
    args = parser.parse_args()
    binary, snapshot, output = (p.resolve() for p in (args.binary, args.snapshot, args.output))
    verify(snapshot)
    output.mkdir()
    with tempfile.TemporaryDirectory() as home:
        env = {"HOME": home, "PATH": os.environ["PATH"], "LC_ALL": "C", "GIT_CONFIG_NOSYSTEM": "1"}
        writer = csv.writer(sys.stdout, delimiter="\t", lineterminator="\n")
        writer.writerow(["id", "family", "locale", "catalog", "field", "error_type", "input", "eece854", "observed"])
        replay_fields(binary, snapshot, output, env, writer, args.legacy_exit_code)
        replay_controls(binary, snapshot, output, env, args.legacy_exit_code)


if __name__ == "__main__":
    main()
