"""Replay fixed catalogs with check-po binaries built at the given revisions."""

import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time

from freeze import BASELINE, LOCALES, REFERENCE, REVISION
from score import evaluate, structured_messages


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify(snapshot):
    manifest = json.loads((snapshot / "manifest.json").read_text())
    files = manifest["files"]
    required = {"fixed/command-list.txt"}
    required.update(f"fixed/po/{locale}.po" for locale in LOCALES)
    required.update("reference/po/" + name for name in REFERENCE)
    if (manifest["baseline"], manifest["revision"]) != (BASELINE, REVISION) or set(files) != required:
        raise ValueError("invalid corpus revisions or snapshot inventory")
    for name, record in files.items():
        actual = digest(snapshot / name)
        if actual != record["sha256"] or (name.startswith("reference/") and
                                          actual != REFERENCE[Path(name).name]):
            raise ValueError(f"snapshot hash mismatch for {name}")
    return manifest


def coverage(template, entries):
    def key(entry):
        return entry.get("msgctxt"), entry["msgid"], entry.get("msgid_plural")

    active = {key(e): e for e in entries if not e.get("obsolete")}
    expected = {key(e) for e in template}
    counts = Counter(obsolete=sum(bool(e.get("obsolete")) for e in entries),
                     extra=len(set(active) - expected))
    for token in expected:
        entry = active.get(token)
        if entry is None:
            counts["missing"] += 1
        elif entry.get("fuzzy"):
            counts["fuzzy"] += 1
        elif not entry.get("msgstr") or not all(entry["msgstr"]):
            counts["empty"] += 1
        else:
            counts["translated"] += 1
    return counts


def entries(binary, path, env):
    data = subprocess.check_output([binary, "msg-select", "--json", "-o", "-", path],
                                   cwd=path.parent, env=env)
    return json.loads(data)["entries"] if data.strip() else []


def classify(output):
    sections = {"pattern": [], "other": []}
    section = "other"
    for line in output.splitlines():
        if line and not line[0].isspace():
            section = "pattern" if line.endswith("msgid/msgstr pattern check") else "other"
        sections[section].append(line)
    return sections


def pattern_evidence(bodies, *, current=False, findings=None):
    # Only diagnostics before the excerpts count. Every physical line of
    # a multiline translation has the same ERROR prefix as the diagnostic.
    state = "start"
    separator = False
    for body in bodies:
        # Blank lines also occur inside translated text. A new diagnostic
        # after a separator starts the next excerpt pair.
        diagnostic = re.fullmatch(r'mismatched patterns: .+|initial letter case mismatch|'
                                  r'[^:]+: expected ".*", found ".*"', body)
        # Current runners can print a colon inside a long option's value
        # name even in the old layout. Keep legacy evidence unchanged.
        if current and not diagnostic:
            diagnostic = re.fullmatch(r'--filter=blob:limit value: expected ".*", found ".*"', body)
        if state == "translation" and separator and diagnostic:
            state = "start"
        if state in ("start", "finding"):
            if diagnostic:
                state = "finding"
            elif state == "finding" and body.startswith(">> msgid:"):
                state = "source"
            elif state != "finding" or not body.startswith("field overlap needs review: "):
                return False
            if state == "finding" and findings is not None:
                findings.append(body)
        elif state == "source" and body.startswith(">> msgstr:"):
            state = "translation"
        elif state == "translation" and body.startswith(">> msgid:"):
            return False
        separator = not body
    return state == "translation" and separator


def legacy_section(title, bodies):
    if title == "msgid/msgstr pattern check":
        return pattern_evidence(bodies)
    if title == "Obsolete #~ entries":
        return len(bodies) == 1 and re.fullmatch(
            r"you have [1-9]\d* obsolete entries, please remove them", bodies[0])
    if title == "Incomplete translations found":
        evidence = (r"[1-9]\d* (?:new string\(s\) in POT file, but not in your PO file|"
                    r"obsolete string\(s\) in your PO file, which must be removed)")
    elif title == "Entry order mismatch":
        evidence = r"[1-9]\d* entr\(ies\) out of order compared to the POT file"
    else:
        return False
    # The historical checker also reported read and parse failures under
    # the completeness banner. Reject any unrecognized body, even after
    # a confirmed finding in this or another section.
    found = False
    for body in bodies:
        if re.fullmatch(evidence, body):
            found = True
        elif not re.fullmatch(
                r'> (?:POT file:.*|PO file:.*|\.\.\.)|'
                r'[1-9]\d* (?:fuzzy|untranslated) string\(s\) in your PO file|'
                r'Please run "git-po-helper update PO-FILE" to update your po file,|'
                r'and translate the new strings in it\.|'
                r'Please run "make po-update PO_FILE=po/XX.po" in the Git|'
                r'project to reorder entries to match the POT file\.|', body):
            return False
    return found


def catalog_header(lines, name):
    # These runners use LC_ALL=C and one catalog per invocation.
    if len(lines) < 2 or lines[0] != "ℹ️ Syntax check with msgfmt":
        return False
    return re.fullmatch(rf"\s*INFO\s+\[{name}\]\s+\d+ translated messages?"
                        r"(?:, \d+ (?:fuzzy translations?|untranslated messages?))*\.", lines[1])


def legacy_evidence(lines, name, failed):
    if not failed:
        return len(lines) == 2
    title, bodies = None, []
    for line in lines[2:-1]:
        if line.startswith("❌ "):
            if title is not None and not legacy_section(title, bodies):
                return False
            title, bodies = line[2:], []
        else:
            match = re.fullmatch(rf"\s*ERROR\s+\[{name}\]\s*(.*)", line)
            if title is None or not match:
                return False
            bodies.append(match[1].strip())
    return legacy_section(title, bodies)


def current_evidence(rows, name, failed, totals=None):
    # A single check-po invocation may have several sections, but only
    # one pattern section. Its --report-typos=error layout may be old or new.
    starts = [i for i, line in enumerate(rows) if line and not line[0].isspace()]
    if rows and (not starts or starts[0] != 0):
        return False
    error = False
    seen = set()
    for start, end in zip(starts, starts[1:] + [len(rows)]):
        title = rows[start]
        body = rows[start + 1:end]
        # Replay always supplies a template or disables comparison, and
        # disables filter checks. A comparison failure is never a finding.
        if title in seen or not body or title not in {
                "❌ msgid/msgstr pattern check", "❌ Locale name", "❌ Project name",
                "❌ Syntax of PO header meta lines", "❌ gettext compatibility",
                "❌ PO format compatibility", "❌ Plural mismatch", "⚠️ PO Unicode controls",
                "❌ Obsolete #~ entries", "❌ Incomplete translations found",
                "⚠️ Incomplete translations found", "❌ Entry order mismatch"}:
            return False
        seen.add(title)
        level = "ERROR" if title.startswith("❌ ") else "WARNING"
        error |= level == "ERROR"
        location = r"(?::[1-9]\d*)?" if title in {
            "❌ PO format compatibility", "⚠️ PO Unicode controls", "❌ msgid/msgstr pattern check"} else ""
        row = re.compile(rf" +{level} +\[{name}{location}\] +(.*)")
        first = row.fullmatch(body[0])
        if not first:
            return False
        if title != "❌ msgid/msgstr pattern check":
            indent = " " * first.start(1)
            if any(line.strip() and not line.startswith(indent) and not row.fullmatch(line)
                   for line in body[1:]):
                return False
            count = sum(bool(row.fullmatch(line)) for line in body)
        else:
            if all(row.fullmatch(line) for line in body):
                findings = []
                if not pattern_evidence([row.fullmatch(line)[1].strip() for line in body],
                                        current=True, findings=findings):
                    return False
            else:
                findings, valid = structured_messages(None, body, row=row)
                if not valid:
                    return False
            count = len(findings)
            if totals is not None:
                totals["Pattern checks"] = count
        if totals is not None:
            totals["Errors" if level == "ERROR" else "Warnings"] += count
    return error == failed


def modern_evidence(lines, name, fmt, code):
    # Never infer the format from the prefix. A truncated result report
    # can look exactly like a complete classic success.
    if not lines or code not in (0, 1):
        return False
    failed = code == 1
    warning = any(line.startswith("⚠️ ") for line in lines)
    expected = "❌ Result: FAILED" if failed else (
        "✅ Result: PASSED WITH WARNINGS" if warning else "✅ Result: PASSED")
    if lines[-1] != expected:
        return False
    rows = lines[:-1]
    counts = {}
    failures = Counter()
    if failed or warning:
        if "Summary" not in rows:
            return False
        split = rows.index("Summary")
        summary = [line for line in rows[split + 1:] if line]
        rows = rows[:split]
        status = "failed" if failed else "passed"
        if (len(summary) < 3 or not re.fullmatch(r"Check +Result", summary[0])
                or not re.fullmatch(rf"Files +1 checked, 1 {status}", summary[1])
                or not re.fullmatch(r"Syntax +1 passed", summary[2])):
            return False
        if failed:
            failure = re.fullmatch(rf"- {name}: (.+)", summary[-1])
            if summary[-2] != "Failures" or not failure:
                return False
            for reason in failure[1].split(", "):
                part = re.fullmatch(r"([1-9]\d*) (.+)", reason)
                if not part:
                    return False
                failures["Errors"] += int(part[1])
                if part[2] in ("pattern issue", "pattern issues"):
                    failures["Pattern checks"] += int(part[1])
            summary = summary[:-2]
        for line in summary[3:]:
            match = re.fullmatch(r"([A-Za-z ]+?) +([1-9]\d*)(?: (?:errors?|warnings?)(?:, [1-9]\d* warnings?)?)?", line)
            if not match or match[1] in counts:
                return False
            counts[match[1]] = int(match[2])
            if match[1] == "Pattern checks" and not re.fullmatch(r"Pattern checks +\d+ errors?", line):
                return False
        if ("Errors" in counts) != failed or ("Warnings" in counts) != warning:
            return False
    if fmt == "result":
        if not catalog_header(rows, name):
            return False
        rows = rows[2:]
    else:
        if "Translation statistics" not in rows:
            return False
        split = rows.index("Translation statistics")
        table = [line for line in rows[split + 1:] if line]
        rows = rows[:split]
        if len(table) != 2:
            return False
        columns = table[0].split()
        base = ["File", "Translated", "Fuzzy", "Untranslated"]
        if columns not in (base, base + ["Missing", "Extra"]):
            return False
        if not re.fullmatch(name + r"(?: +\d+)" * (len(columns) - 1), table[1]):
            return False
    while rows and not rows[-1]:
        rows.pop()
    totals = Counter()
    if not current_evidence(rows, name, failed, totals):
        return False
    return (all(counts.get(key, 0) == totals[key] for key in ("Errors", "Warnings", "Pattern checks"))
            and all(failures[key] == totals[key] for key in ("Errors", "Pattern checks")))


def checked_sections(run, runner, catalog, *, legacy=False, report_format="classic"):
    output = run.stdout.decode("utf-8", "replace")
    lines = output.splitlines()
    # Frozen catalogs pass msgfmt and produce their own statistics line.
    # A completed check with findings returns 1 and its final command error.
    name = re.escape(Path(catalog).name)
    failed = bool(lines and lines[-1] == "ERROR: check-po command failed")
    if legacy:
        report_format = "legacy"
    # Unicode warnings precede msgfmt. Validate the section with the other
    # diagnostics while retaining the original order in the recorded log.
    if report_format in ("classic", "result") and lines[:1] == ["⚠️ PO Unicode controls"]:
        first = next((i for i, line in enumerate(lines[1:], 1)
                      if line and not line[0].isspace()), len(lines))
        lines = lines[first:first + 2] + lines[:first] + lines[first + 2:]
    if report_format == "legacy":
        valid = (catalog_header(lines, name) and run.returncode == (255 if failed else 0)
                 and legacy_evidence(lines, name, failed))
    elif report_format == "classic":
        valid = (catalog_header(lines, name) and run.returncode == int(failed)
                 and current_evidence(lines[2:-1] if failed else lines[2:], name, failed))
    else:
        valid = report_format in ("result", "summary") and modern_evidence(
            lines, name, report_format, run.returncode)
    if not valid:
        raise ValueError(f"{runner} did not complete check-po on {catalog} "
                         f"(exit {run.returncode}): {output[-500:]}")
    sections = classify(output)
    while sections["pattern"] and not sections["pattern"][-1]:
        sections["pattern"].pop()
    return sections


def replay(snapshot, output, baseline, candidate, revision, family_programs, cases=(),
           legacy_runners=(), report_formats=()):
    runs = [("baseline", baseline), ("candidate", candidate)] + family_programs
    if len(dict(runs)) != len(runs):
        raise ValueError("duplicate runner name")
    formats = {}
    for option in [f"{label}=legacy" for label in legacy_runners] + list(report_formats):
        label, _, fmt = option.partition("=")
        if label not in dict(runs) or label in formats or fmt not in ("legacy", "classic", "result", "summary"):
            raise ValueError(f"invalid or duplicate report format: {option}")
        formats[label] = fmt
    for label, _ in runs:
        formats.setdefault(label, "classic")
    manifest = verify(snapshot)
    if output.exists():
        raise ValueError(f"output already exists: {output}")
    pot = snapshot / "reference/po/git.pot"
    with tempfile.TemporaryDirectory(dir=output.parent) as tmp:
        home = Path(tmp)
        env = {"HOME": tmp, "PATH": os.environ["PATH"], "LC_ALL": "C",
               "GIT_CONFIG_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0"}
        result = home / "result"
        result.mkdir()
        report = {"baseline": BASELINE, "candidate": revision, "corpus": REVISION,
                  "runners": {name: digest(binary) for name, binary in runs},
                  "tools": {}, "catalogs": {}}
        for tool, flag in [("go", "version"), ("git", "--version"), ("msgfmt", "--version")]:
            report["tools"][tool] = subprocess.check_output([tool, flag], env=env,
                                                            text=True).splitlines()[0]
        template = entries(baseline, pot, env)
        for name in sorted(manifest["files"]):
            if not name.endswith(".po"):
                continue
            path = snapshot / name
            catalog = {"coverage": coverage(template, entries(baseline, path, env)), "runs": {}}
            report["catalogs"][name] = catalog
            for label, program in runs:
                command = [program, "check-po", f"--pot-file={pot}", "--no-check-filter",
                           "--report-typos=error", path.name]
                start = time.monotonic()
                run = subprocess.run(command, cwd=path.parent, env=env, stdout=subprocess.PIPE,
                                     stderr=subprocess.STDOUT)
                elapsed = time.monotonic() - start
                log = result / label / (name + ".log")
                log.parent.mkdir(parents=True, exist_ok=True)
                log.write_bytes(run.stdout)
                fmt = formats[label]
                catalog["runs"][label] = {"exit_code": run.returncode, "seconds": elapsed,
                                          "legacy_exit_code": fmt == "legacy", "report_format": fmt,
                                          "sections": checked_sections(run, label, name, report_format=fmt)}
        if cases:
            report["labeled"] = evaluate(cases, snapshot, result, runs, env, checked_sections,
                                         formats=formats)
        (result / "report.json").write_text(json.dumps(report, ensure_ascii=False,
                                                       sort_keys=True, indent=2), encoding="utf-8")
        os.rename(result, output)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--baseline", required=True, type=Path)
    parser.add_argument("--candidate", required=True, type=Path)
    parser.add_argument("--candidate-revision", required=True)
    parser.add_argument("--report-format", metavar="RUNNER=FORMAT", action="append", default=[],
                        help="select legacy, classic (default), result or summary per runner")
    parser.add_argument("--legacy-exit-code", metavar="RUNNER", action="append", default=[],
                        help="verify historical exit 255 for baseline, candidate or a named family (repeatable)")
    parser.add_argument("--cases", type=Path, help="JSON array of annotated target fields")
    parser.add_argument("--family", nargs=2, action="append", default=[], metavar=("NAME", "BINARY"),
                        help="also run an offline check-po build with this candidate family enabled")
    args = parser.parse_args()
    if any(not name.isidentifier() for name, _ in args.family):
        parser.error("family names must be identifiers")
    try:
        replay(args.snapshot.resolve(), args.output.resolve(), args.baseline.resolve(),
               args.candidate.resolve(), args.candidate_revision,
               [(name, Path(program).resolve()) for name, program in args.family],
               json.loads(args.cases.read_text(encoding="utf-8")) if args.cases else [],
               args.legacy_exit_code, args.report_format)
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"replay: {error}\n")


if __name__ == "__main__":
    main()
