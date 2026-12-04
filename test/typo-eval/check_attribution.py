"""Exercise field attribution using real baseline and current check-po binaries."""

import argparse
import json
import os
from pathlib import Path
import tempfile

from replay import checked_sections
from score import evaluate


def check(baseline, current, reference_po):
    msgid = "Use checkout.defaultRemote=origin with --force"
    wrong_option = "mismatched patterns: --force, --frce"
    changed_value = 'checkout.defaultRemote value: expected "origin", found "origine"'
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        env = {"HOME": tmp, "PATH": os.environ["PATH"], "LC_ALL": "C",
               "GIT_CONFIG_NOSYSTEM": "1"}
        po = root / "reference" / "po" / "fr.po"
        po.parent.mkdir(parents=True)
        header = reference_po.read_text(encoding="utf-8").split("\n\n", 1)[0]
        runs = [("baseline", baseline), ("candidate", current)]
        cases, entries = [], []
        for context, remote, truth in [("example", "origine", "error"),
                                       ("instruction", "origin", "valid")]:
            text = "Utiliser checkout.defaultRemote=" + remote + " avec --frce"
            entries.append(f'msgctxt "{context}"\nmsgid "{msgid}"\nmsgstr "{text}"')
            cases.append({"id": context, "msgctxt": context, "locale": "fr",
                          "catalog": "reference", "msgid": msgid, "plural_index": 0,
                          "field": "checkout.defaultRemote/value/1", "rule": "inline-config",
                          "error_type": "changed-value", "rationale": "The example requires origin.",
                          "truth": truth, "target_diagnostics": [changed_value],
                          "field_literal": "checkout.defaultRemote=" + remote,
                          "other_diagnostics": [wrong_option]})
        plural = msgid + " twice"
        entries.append(f'msgid "{msgid}"\nmsgid_plural "{plural}"\n'
                       'msgstr[0] "Utiliser checkout.defaultRemote=origin avec --frce"\n'
                       'msgstr[1] "Utiliser checkout.defaultRemote=origine avec --frce"')
        cases.append(dict(cases[0], id="plural", msgid_plural=plural, plural_index=1))
        del cases[-1]["msgctxt"]
        for order, sequence in enumerate((entries, entries[::-1])):
            po.write_text(header + "\n\n" + "\n\n".join(sequence) + "\n", encoding="utf-8")
            results = evaluate(cases, root, root / str(order), runs, env, checked_sections)
            for context, expected in [("example", ["FN", "TP"]), ("instruction", ["TN", "TN"])]:
                outcomes = results["cases"][context]["runs"]
                for (label, _), want in zip(runs, expected):
                    if outcomes[label]["outcome"] != want or outcomes[label]["other"] != [wrong_option]:
                        raise ValueError(f"{context}, order {order}, {label}: {outcomes[label]}")
                selected = json.loads((root / str(order) / "cases" / context /
                                       "entry.json").read_text(encoding="utf-8"))
                if [e.get("msgctxt") for e in selected["entries"]] != [context]:
                    raise ValueError(f"wrong isolated context for {context}")
            for label, result in results["cases"]["plural"]["runs"].items():
                if (result["outcome"], result["reason"]) != ("pending", "plural diagnostic lacks form attribution"):
                    raise ValueError(f"ambiguous plural, {label}: {result}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", type=Path)
    parser.add_argument("current", type=Path)
    parser.add_argument("reference_po", type=Path, help="French PO supplying the original header")
    args = parser.parse_args()
    check(args.baseline.resolve(), args.current.resolve(), args.reference_po)
