"""Isolate annotated PO cases and score only their nominated field and error."""

from collections import Counter, defaultdict
import json
import re
import subprocess


def identity(entry):
    return tuple(entry.get(k) for k in ("msgctxt", "msgid", "msgid_plural"))


def isolate(binary, catalog, case, directory, env):
    # Use the baseline reader and writer for both runners, retaining comments,
    # format flags, the complete plural entry and the original PO header.
    matches = [e for e in catalog["entries"] if not e.get("obsolete")
               and identity(e) == identity(case)]
    if len(matches) != 1:
        raise ValueError(f"{case['id']}: expected one active source entry, found {len(matches)}")
    entry = dict(matches[0])
    entry["msgstr"] = list(entry["msgstr"])
    form = case["plural_index"]
    if form not in range(len(entry["msgstr"])):
        raise ValueError(f"{case['id']}: invalid plural index {form}")
    if "replacement" in case:
        entry["msgstr"][form] = case["replacement"]
    document = directory / "entry.json"
    document.write_text(json.dumps(dict(catalog, entries=[entry]), ensure_ascii=False),
                        encoding="utf-8")
    po = directory / (case["locale"] + ".po")
    subprocess.run([binary, "msg-select", "-o", po, document], env=env, check=True)
    return po, entry


def diagnostic_messages(entry, lines):
    # check-po logs every physical line of its msgid and msgstr excerpts
    # with the same severity as the actual findings. Match the complete
    # excerpt pair against the isolated entry before consuming any lines.
    bodies = []
    for line in lines:
        match = re.match(r"^\s*(?:ERROR|WARNING)\s+\[[^]]+\]\s*(.*)$", line)
        if match:
            bodies.append(match[1].strip())
    escapes = {"n": "\n", "r": "\r", "t": "\t", '"': '"', "\\": "\\"}
    excerpts = []
    for i, target in enumerate(entry["msgstr"]):
        source = entry.get("msgid_plural") if i else entry["msgid"]
        if source is None:
            continue
        pair = []
        for marker, value in ((">> msgid: ", source), (">> msgstr: ", target)):
            decoded = re.sub(r'\\([nrt"\\])', lambda m: escapes[m[1]], value)
            pair.extend(s.strip() for s in (marker + decoded).split("\n"))
        excerpts.append(pair)
    messages = []
    i = 0
    while i < len(bodies):
        if bodies[i].startswith(">> "):
            pair = next((p for p in excerpts if bodies[i:i + len(p)] == p), None)
            if pair is None:
                return messages, False
            i += len(pair)
        else:
            if bodies[i]:
                messages.append(bodies[i])
            i += 1
    return messages, True


def score(case, entry, lines):
    # Unknown diagnostics and unverified excerpts require review.
    messages, verified = diagnostic_messages(entry, lines)
    target = set(case["target_diagnostics"])
    other = set(case.get("other_diagnostics", []))
    if target & other or not target:
        raise ValueError(f"{case['id']}: ambiguous or empty signature labels")
    hit = bool(target.intersection(messages))
    value = entry["msgstr"][case["plural_index"]]
    literal = case["field_literal"]
    reason = ""
    if value == "":
        reason = "selected translation form is empty"
    elif case["truth"] == "uncertain":
        reason = "unresolved annotation"
    elif not verified or set(messages) - target - other or (lines and not messages):
        reason = "unclassified pattern diagnostic"
    elif messages and len(entry["msgstr"]) > 1:
        # Legacy output has no plural index. Be conservative even when the
        # strings differ: continuation lines and duplicates are legal.
        reason = "plural diagnostic lacks form attribution"
    elif hit and (not literal or value.count(literal) != 1):
        reason = "diagnostic lacks a unique target span"
    if case["truth"] not in ("error", "valid", "uncertain"):
        raise ValueError(f"{case['id']}: invalid truth label")
    outcome = ("TP" if hit else "FN") if case["truth"] == "error" else ("FP" if hit else "TN")
    return {"outcome": "pending" if reason else outcome, "reason": reason,
            "diagnostics": messages, "other": [m for m in messages if m in other]}


def evaluate(cases, snapshot, output, runs, env, checked_sections, legacy_runners=()):
    catalogs = {}
    results = {}
    counts = defaultdict(Counter)
    for case in cases:
        name, locale, catalog_name = case["id"], case["locale"], case["catalog"]
        if (not re.fullmatch(r"[A-Za-z0-9_-]+", name) or name in results or
                not re.fullmatch(r"[a-zA-Z_]+", locale) or catalog_name not in ("fixed", "reference")):
            raise ValueError(f"invalid or duplicate case: {name}")
        if not all(case.get(key) for key in ("field", "error_type", "rule", "rationale")):
            raise ValueError(f"{name}: incomplete field annotation")
        path = snapshot / catalog_name / "po" / (locale + ".po")
        if path not in catalogs:
            raw = subprocess.check_output([runs[0][1], "msg-select", "--json", "-o", "-", path],
                                          env=env)
            catalogs[path] = json.loads(raw)
        directory = output / "cases" / name
        directory.mkdir(parents=True)
        po, entry = isolate(runs[0][1], catalogs[path], case, directory, env)
        results[name] = {"annotation": case, "runs": {}}
        for label, program in runs:
            run = subprocess.run([program, "check-po", "--pot-file=no", "--no-check-filter",
                                  "--report-typos=error", po], env=env, cwd=directory,
                                 stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            (directory / (label + ".log")).write_bytes(run.stdout)
            legacy = label in legacy_runners
            section = checked_sections(run, label, po, legacy=legacy)["pattern"]
            result = score(case, entry, section)
            result.update(exit_code=run.returncode, legacy_exit_code=legacy)
            results[name]["runs"][label] = result
            group = (label, locale, case["rule"], "injected" if "replacement" in case else "real")
            counts[group][result["outcome"]] += 1
    totals = [{"runner": runner, "locale": locale, "rule": rule, "source": source,
               "counts": dict(count), "denominator": sum(count.values()) - count["pending"]}
              for (runner, locale, rule, source), count in sorted(counts.items())]
    for record in results.values():
        baseline = record["runs"]["baseline"]["outcome"]
        record["transitions"] = {label: [baseline, result["outcome"]]
                                 for label, result in record["runs"].items()
                                 if label != "baseline" and "pending" not in (baseline, result["outcome"])}
    return {"cases": results, "totals": totals}
