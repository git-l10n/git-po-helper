"""Isolate annotated PO cases and score only their nominated field and error."""

from collections import Counter, defaultdict
import json
import re
import subprocess
import unicodedata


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


def decoded_forms(entry):
    escapes = {"n": "\n", "r": "\r", "t": "\t", '"': '"', "\\": "\\"}
    for i, target in enumerate(entry["msgstr"]):
        source = entry.get("msgid_plural") if i else entry["msgid"]
        if source is not None:
            yield tuple(re.sub(r'\\([nrt"\\])', lambda m: escapes[m[1]], value)
                        for value in (source, target))


# Match util/report.go's URL token boundaries, including Go's ASCII \s.
REPORT_URL = re.compile(r'[a-zA-Z][a-zA-Z0-9+.-]*://[^ \t\n\f\r<>"]+')
REPORT_USERINFO = re.compile(r'://[^/?# \t\n\f\r<>"]*@')


def redacted_line(line):
    # Redact before escaping non-printable characters, as diagnosticLine does.
    def redact(match):
        public = re.split(r"[?#]", match[0], maxsplit=1)[0]
        return REPORT_USERINFO.sub("://", public)

    return REPORT_URL.sub(redact, line)


def matches_display(expected, actual):
    # Go and Python may disagree on whether a rune is already assigned.
    # Match only that rune or its exact Go escape. Never allow raw controls.
    escapes = dict(zip("\a\b\f\r\t\v", "abfrtv"))
    offset = 0
    for c in expected:
        n = ord(c)
        if (c.isprintable() or unicodedata.category(c) == "Cn") and actual.startswith(c, offset):
            offset += 1
            continue
        if c in escapes:
            token = "\\" + escapes[c]
        elif n < 32 or n == 127:
            token = f"\\x{n:02x}"
        elif n < 128:
            return False
        else:
            token = f"\\u{n:04x}" if n <= 65535 else f"\\U{n:08x}"
        if not actual.startswith(token, offset):
            return False
        offset += len(token)
    return offset == len(actual)


def excerpt_blocks(entry, indent):
    # Match exact pairs, not just markers. Translation text can itself
    # contain headings, diagnostics and blank lines.
    for source, target in decoded_forms(entry):
        block = []
        for label, value in (("Source:", source), ("Translation:", target)):
            block.append(indent + label)
            block.extend(indent + "  " + redacted_line(s) if s else ""
                         for s in value.split("\n"))
        yield block


REPORT_ROW = re.compile(r"^ *(?:ERROR|WARNING) +\[[^]]+\] *(.*)$")
QUOTED = r'"(?:[^"\\]|\\(?:[abfnrtv"\\]|x[\da-f]{2}|u[\da-f]{4}|U[\da-f]{8}))*"'


def structured_messages(entry, lines, forms=None, row=REPORT_ROW, evidence=None):
    messages = []
    group = []
    i = 0
    while i < len(lines):
        finding = row.fullmatch(lines[i])
        if not finding:
            return messages, False
        indent = " " * finding.start(1)
        rule = finding[1]
        index = re.match(r"msgstr\[(0|[1-9]\d*)\] ", rule)
        group.append(int(index[1]) if index else None)
        if index:
            rule = rule[index.end():]
        i += 1
        if re.fullmatch(r"initial letter case mismatch|mismatched patterns: .+|"
                        r"field overlap needs review: .+", rule):
            messages.append(rule)
        else:
            values = []
            for label in ("Expected", "Found"):
                if i == len(lines):
                    return messages, False
                field = re.fullmatch(indent + label + ": (" + QUOTED + ")", lines[i])
                if not rule or not field:
                    return messages, False
                values.append(field[1])
                i += 1
            messages.append(f"{rule}: expected {values[0]}, found {values[1]}")
        if i < len(lines) and row.fullmatch(lines[i]):
            continue  # More findings before the shared excerpt.
        if entry is None:
            # Catalog replay can verify framing only. Isolated scoring
            # always verifies the exact source and translation below.
            for label in ("Source:", "Translation:"):
                if i == len(lines) or lines[i] != indent + label:
                    return messages, False
                i += 1
                start = i
                while i < len(lines) and (lines[i] in ("", indent) or lines[i].startswith(indent + "  ")):
                    i += 1
                if not any(s not in ("", indent) for s in lines[start:i]):
                    return messages, False
        else:
            index = group[0]
            if any(n != index for n in group) or (index is not None and not entry.get("msgid_plural")):
                return messages, False
            pairs = excerpt_blocks(entry, indent)
            pair = next((p for n, p in enumerate(pairs) if (index is None or n == index)
                         and i + len(p) <= len(lines)
                         and all(matches_display(s, "" if line == indent else line)
                                 for s, line in zip(p, lines[i:i + len(p)]))), None)
            if not pair:
                return messages, False
            if evidence is not None:
                excerpt = tuple(line[len(indent):] for line in pair)
                evidence.update((m, excerpt) for m in messages[-len(group):])
            i += len(pair)
        if forms is not None:
            forms.extend(group)
        # A shared excerpt can have a separate suggestion per finding.
        for _ in group:
            if i >= len(lines) or not re.fullmatch(indent + r"Fix: \S.*", lines[i]):
                break
            i += 1
        group.clear()
    return messages, True


def diagnostic_messages(entry, lines, forms=None, evidence=None):
    rows = lines[1:] if lines and lines[0].endswith("msgid/msgstr pattern check") else lines
    if any(not REPORT_ROW.match(line) for line in rows):
        return structured_messages(entry, rows, forms, evidence=evidence)
    # check-po logs every physical line of its msgid and msgstr excerpts
    # with the same severity as the actual findings. Match the complete
    # excerpt pair against the isolated entry before consuming any lines.
    bodies = [REPORT_ROW.match(line)[1].strip() for line in rows]
    excerpts = []
    for source, target in decoded_forms(entry):
        pair = []
        for marker, value in ((">> msgid: ", source), (">> msgstr: ", target)):
            pair.extend(s.strip() for s in (marker + value).split("\n"))
        excerpts.append(pair)
    messages = []
    start = 0
    i = 0
    while i < len(bodies):
        if bodies[i].startswith(">> "):
            matches = [n for n, p in enumerate(excerpts) if bodies[i:i + len(p)] == p]
            if not matches:
                return messages, False
            if evidence is not None:
                # Only compare the excerpt, never infer a legacy plural index.
                blocks = {tuple(p) for n, p in enumerate(excerpt_blocks(entry, "")) if n in matches}
                if len(blocks) == 1:
                    excerpt = blocks.pop()
                    evidence.update((m, excerpt) for m in messages[start:])
            start = len(messages)
            pair = excerpts[matches[0]]
            i += len(pair)
        else:
            if bodies[i]:
                messages.append(bodies[i])
            i += 1
    return messages, True


def score(case, entry, lines, evidence=None):
    # Unknown diagnostics and unverified excerpts require review.
    forms = []
    messages, verified = diagnostic_messages(entry, lines, forms, evidence)
    target = set(case["target_diagnostics"])
    other = set(case.get("other_diagnostics", []))
    if target & other or not target:
        raise ValueError(f"{case['id']}: ambiguous or empty signature labels")
    plural = bool(entry.get("msgid_plural")) or len(entry["msgstr"]) > 1
    if not forms:
        forms = [None] * len(messages)
    hit = any(m in target and (not plural or n == case["plural_index"])
              for m, n in zip(messages, forms))
    value = entry["msgstr"][case["plural_index"]]
    literal = case["field_literal"]
    reason = ""
    if value == "":
        reason = "selected translation form is empty"
    elif case["truth"] == "uncertain":
        reason = "unresolved annotation"
    elif not verified or set(messages) - target - other or (lines and not messages):
        reason = "unclassified pattern diagnostic"
    elif messages and plural and None in forms:
        # Legacy output has no plural index. Be conservative even when the
        # strings differ: continuation lines and duplicates are legal.
        reason = "plural diagnostic lacks form attribution"
    elif hit and (not literal or value.count(literal) != 1):
        reason = "diagnostic lacks a unique target span"
    if case["truth"] not in ("error", "valid", "uncertain"):
        raise ValueError(f"{case['id']}: invalid truth label")
    outcome = ("TP" if hit else "FN") if case["truth"] == "error" else ("FP" if hit else "TN")
    return {"outcome": "pending" if reason else outcome, "reason": reason, "forms": forms,
            "diagnostics": messages, "other": [m for m in messages if m in other]}


def evaluate(cases, snapshot, output, runs, env, checked_sections, legacy_runners=(), formats=None):
    catalogs = {}
    results = {}
    evidence = {}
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
                                  "--report-typos=error", po.name], env=env, cwd=directory,
                                 stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            (directory / (label + ".log")).write_bytes(run.stdout)
            fmt = formats[label] if formats else ("legacy" if label in legacy_runners else "classic")
            section = checked_sections(run, label, po, report_format=fmt)["pattern"]
            evidence[name, label] = Counter()
            result = score(case, entry, section, evidence[name, label])
            result.update(exit_code=run.returncode, legacy_exit_code=fmt == "legacy", report_format=fmt)
            results[name]["runs"][label] = result
            group = (label, locale, case["rule"], "injected" if "replacement" in case else "real")
            counts[group][result["outcome"]] += 1
    totals = [{"runner": runner, "locale": locale, "rule": rule, "source": source,
               "counts": dict(count), "denominator": sum(count.values()) - count["pending"]}
              for (runner, locale, rule, source), count in sorted(counts.items())]
    attribution_count = 0
    for name, record in results.items():
        baseline = record["runs"]["baseline"]["outcome"]
        record["transitions"] = {label: [baseline, result["outcome"]]
                                 for label, result in record["runs"].items()
                                 if label != "baseline" and "pending" not in (baseline, result["outcome"])}
        changes = record["attribution_changes"] = {}
        old = record["runs"]["baseline"]
        for label, new in record["runs"].items():
            if (old["reason"] == "plural diagnostic lacks form attribution"
                    and new["outcome"] != "pending" and all(n is None for n in old["forms"])
                    and evidence[name, "baseline"].total() == len(old["diagnostics"])
                    and evidence[name, "baseline"] == evidence[name, label]):
                changes[label] = {"plural_index": record["annotation"]["plural_index"],
                                  "baseline": baseline, "candidate": new["outcome"],
                                  "reason": old["reason"], "diagnostics": new["diagnostics"],
                                  "forms": new["forms"]}
                attribution_count += 1
    return {"cases": results, "totals": totals, "attribution_count": attribution_count}
