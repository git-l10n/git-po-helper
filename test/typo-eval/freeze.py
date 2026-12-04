"""Freeze the input trees for offline check-po comparisons."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


BASELINE = "dcf8e7aa87f75b22179fce333bdfb1b16a979a79"
# Git v2.56.0 (peeled tag).
REVISION = "a018953688f1b10bddf91bff8747068f5f4746a4"
LOCALES = "af bg ca de el es fr ga id is it ko pl pt_BR pt_PT ru sv tr uk vi zh_CN zh_TW".split()
REFERENCE = {
    "git.pot": "2b05a733a92b1dc8ee07b10975fe09693fe9b502eac2881388636811b9d650e8",
    "bg.po": "f4d869358a755d2e13eb5236c231aaf1e296573da9e4f9d27366e7562116dd23",
    "fr.po": "18169e0f6fc8fc7ee6b351b6f9fa60408c8c3978316b0f2a6be870d2ba54de4c",
    "zh_CN.po": "2fc5066f3257a2d4ea044563565dd178ff2c280b6a66b4b1d59e7a7165386dbf",
}


def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args])


def write_snapshot(repo, po, output, revision=REVISION, locales=LOCALES,
                   reference=REFERENCE):
    if output.exists():
        raise ValueError(f"snapshot already exists: {output}")
    manifest = {"baseline": BASELINE, "revision": revision, "files": {}}
    with tempfile.TemporaryDirectory(dir=output.parent) as tmp:
        staging = Path(tmp) / "snapshot"
        for name in ["command-list.txt"] + [f"po/{lang}.po" for lang in locales]:
            oid = git(repo, "rev-parse", "--verify", f"{revision}:{name}").decode().strip()
            data = git(repo, "cat-file", "blob", oid)
            path = Path("fixed") / name
            (staging / path).parent.mkdir(parents=True, exist_ok=True)
            (staging / path).write_bytes(data)
            manifest["files"][str(path)] = {
                "blob": oid, "sha256": hashlib.sha256(data).hexdigest()
            }
        for name, expected in reference.items():
            data = (po / name).read_bytes()
            if name == "git.pot":
                # Git's generated header includes the local build time.
                header, separator, entries = data.partition(b"\n\n")
                header = re.sub(rb'^"POT-Creation-Date: [^"\n]*\\n"$',
                                lambda _: b'"POT-Creation-Date: 2026-12-04 15:08+0800\\n"',
                                header, count=1, flags=re.MULTILINE)
                data = header + separator + entries
            digest = hashlib.sha256(data).hexdigest()
            if digest != expected:
                raise ValueError(f"SHA-256 mismatch for {name}: expected {expected}, got {digest}")
            path = Path("reference") / "po" / name
            (staging / path).parent.mkdir(parents=True, exist_ok=True)
            (staging / path).write_bytes(data)
            manifest["files"][str(path)] = {"sha256": digest}
        (staging / "manifest.json").write_text(
            json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8"
        )
        os.rename(staging, output)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repo", type=Path, help="local git-l10n/git-po repository")
    parser.add_argument("po", type=Path, help="directory containing the four reference files")
    parser.add_argument("output", type=Path, help="new transferable snapshot directory")
    args = parser.parse_args()
    try:
        write_snapshot(args.repo, args.po, args.output)
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"freeze: {error}\n")
