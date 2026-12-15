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
from score import evaluate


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


def checked_sections(run, runner, catalog):
    output = run.stdout.decode("utf-8", "replace")
    lines = output.splitlines()
    # Frozen catalogs pass msgfmt and produce their own statistics line.
    # A completed check with findings returns 1 and its final command error.
    stats = re.compile(rf"\s*INFO\s+\[{re.escape(Path(catalog).name)}\]\s+\d+ translated messages?\b")
    checked_catalog = ("ℹ️ Syntax check with msgfmt" in lines and
                       any(stats.match(line) for line in lines))
    failed = bool(lines and lines[-1] == "ERROR: check-po command failed")
    if not checked_catalog or run.returncode != (1 if failed else 0):
        raise ValueError(f"{runner} did not complete check-po on {catalog} "
                         f"(exit {run.returncode}): {output[-500:]}")
    return classify(output)


def replay(snapshot, output, baseline, candidate, revision, family_programs, cases=()):
    manifest = verify(snapshot)
    if output.exists():
        raise ValueError(f"output already exists: {output}")
    runs = [("baseline", baseline), ("candidate", candidate)] + family_programs
    if len(dict(runs)) != len(runs):
        raise ValueError("duplicate runner name")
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
                           "--report-typos=error", path]
                start = time.monotonic()
                run = subprocess.run(command, cwd=path.parent, env=env, stdout=subprocess.PIPE,
                                     stderr=subprocess.STDOUT)
                elapsed = time.monotonic() - start
                log = result / label / (name + ".log")
                log.parent.mkdir(parents=True, exist_ok=True)
                log.write_bytes(run.stdout)
                catalog["runs"][label] = {"exit_code": run.returncode, "seconds": elapsed,
                                          "sections": checked_sections(run, label, name)}
        if cases:
            report["labeled"] = evaluate(cases, snapshot, result, runs, env, checked_sections)
        (result / "report.json").write_text(json.dumps(report, ensure_ascii=False,
                                                       sort_keys=True, indent=2), encoding="utf-8")
        os.rename(result, output)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--baseline", required=True, type=Path)
    parser.add_argument("--candidate", required=True, type=Path)
    parser.add_argument("--candidate-revision", required=True)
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
               json.loads(args.cases.read_text(encoding="utf-8")) if args.cases else [])
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"replay: {error}\n")
