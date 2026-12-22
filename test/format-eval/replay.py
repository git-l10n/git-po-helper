"""Replay two check-po binaries against copies of a verified format snapshot."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

import freeze


def verify(root):
    manifest = (root / "manifest.json").read_bytes()
    meta = json.loads(manifest)
    if meta["baseline"] != freeze.BASELINE or meta["revision"] != freeze.REVISION:
        raise ValueError("wrong snapshot revisions")
    names = {"po/" + lang + ".po" for lang in freeze.LOCALES}
    if set(meta["files"]) != names | {"original.pot", "po/git.pot"}:
        raise ValueError("unexpected manifest file list")
    inputs = {}
    for name, entry in meta["files"].items():
        data = (root / name).read_bytes()
        if freeze.digest(data) != entry["sha256"]:
            raise ValueError(f"SHA-256 mismatch for {name}")
        if name in names:
            blob = hashlib.sha1(f"blob {len(data)}\0".encode() + data).hexdigest()
            if blob != entry["blob"]:
                raise ValueError(f"blob mismatch for {name}")
        inputs[name] = data
    pot = inputs["po/git.pot"]
    if freeze.digest(pot) != freeze.REFERENCE or freeze.normalize(inputs.pop("original.pot")) != pot:
        raise ValueError("unexpected template")
    return freeze.digest(manifest), inputs


def run(binary, args, env, inputs):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp).resolve()
        (root / "po").mkdir()
        for name, data in inputs.items():
            (root / name).write_bytes(data)
        try:
            p = subprocess.run([binary, *args], cwd=root, env=env, capture_output=True)
        except OSError as error:
            return {"status": "error", "exit": None, "error": str(error)}
        result = {"exit": p.returncode, "status": {0: "pass", 1: "reject"}.get(p.returncode, "error")}
        for key, data in (("stdout", p.stdout), ("stderr", p.stderr)):
            result[key] = data.decode(errors="surrogateescape")
            result[key + "_normalized"] = result[key].replace(str(root), "<TMP>").replace(tmp, "<TMP>")
        return result


def replay(base, candidate, root):
    manifest, inputs = verify(root)
    msgfmt = shutil.which("msgfmt")
    if not msgfmt:
        raise ValueError("missing msgfmt on PATH")
    path = os.pathsep.join([str(Path(msgfmt).absolute().parent), "/usr/bin", "/bin"])
    env = dict(os.environ, PATH=path, LC_ALL="C")
    version = subprocess.check_output(["msgfmt", "--version"], env=env, text=True).strip()
    if not version:
        raise ValueError("missing msgfmt version")
    report = {"manifest": manifest, "path": path, "msgfmt": version.splitlines()[0],
              "base": str(base), "candidate": str(candidate), "runs": {}}
    failed = False
    for mode, flags in (("default", []), ("git", ["--policy=git-l10n"])):
        args = ["check-po", "--no-check-filter", "--report-typos=none",
                "--pot-file=po/git.pot", *flags, "po"]
        left = run(base.absolute(), args, env, inputs)
        right = run(candidate.absolute(), args, env, inputs)
        error = "error" in (left["status"], right["status"])
        failed |= error
        keys = ("exit", "stdout_normalized", "stderr_normalized")
        report["runs"][mode] = {
            "args": args, "base": left, "candidate": right,
            "equal": not error and all(left[k] == right[k] for k in keys),
        }
    return report, 2 if failed else 0


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("base", "candidate", "snapshot"):
        parser.add_argument(name, type=Path)
    args = parser.parse_args()
    try:
        report, code = replay(args.base, args.candidate, args.snapshot)
    except (OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.CalledProcessError) as e:
        parser.exit(2, f"replay: {e}\n")
    print(json.dumps(report, indent=2))
    parser.exit(code)
