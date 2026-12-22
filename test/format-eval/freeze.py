"""Freeze Git's catalogs and a locally generated template for format replay."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import tempfile

BASELINE = "0cd118fa3031f347493b2ac652f034bc16fd39ff"
# Keep these inputs and the canonical creation time aligned with typo-eval.
REVISION = "a018953688f1b10bddf91bff8747068f5f4746a4"
LOCALES = "af bg ca de el es fr ga id is it ko pl pt_BR pt_PT ru sv tr uk vi zh_CN zh_TW".split()
REFERENCE = "2b05a733a92b1dc8ee07b10975fe09693fe9b502eac2881388636811b9d650e8"


def normalize(data):
    header, separator, body = data.partition(b"\n\n")
    header = re.sub(
        rb'^"POT-Creation-Date: [^"\n]*\\n"$',
        lambda _: b'"POT-Creation-Date: 2026-12-04 15:08+0800\\n"',
        header, count=1, flags=re.MULTILINE,
    )
    return header + separator + body


def digest(data):
    return hashlib.sha256(data).hexdigest()


def tool_versions():
    versions = {"python": platform.python_version()}
    for tool in ("git", "make", "xgettext", "msgcat", "msgfmt"):
        result = subprocess.check_output(
            [tool, "--version"], env=dict(os.environ, LC_ALL="C"), text=True
        ).strip()
        if not result:
            raise ValueError(f"missing version for {tool}")
        versions[tool] = result.splitlines()[0]
    return versions


def write_snapshot(repo, pot, output, revision=REVISION, locales=LOCALES,
                   reference=REFERENCE):
    if output.exists() or output.is_symlink():
        raise ValueError(f"snapshot already exists: {output}")
    raw = pot.read_bytes()
    template = normalize(raw)
    if digest(template) != reference:
        raise ValueError(f"SHA-256 mismatch for git.pot: expected {reference}, got {digest(template)}")

    files = {"po/git.pot": {"sha256": reference}, "original.pot": {"sha256": digest(raw)}}
    manifest = {
        "baseline": BASELINE, "revision": revision, "tools": tool_versions(), "files": files,
    }
    with tempfile.TemporaryDirectory(dir=output.parent) as tmp:
        staging = Path(tmp) / "snapshot"
        (staging / "po").mkdir(parents=True)
        (staging / "original.pot").write_bytes(raw)
        (staging / "po/git.pot").write_bytes(template)
        git = ["git", "--no-replace-objects", "-C", str(repo)]
        for locale in locales:
            name = f"po/{locale}.po"
            oid = subprocess.check_output(
                [*git, "rev-parse", "--verify", f"{revision}:{name}"]
            ).decode().strip()
            data = subprocess.check_output([*git, "cat-file", "blob", oid])
            (staging / name).write_bytes(data)
            files[name] = {"blob": oid, "sha256": digest(data)}
        (staging / "manifest.json").write_text(
            json.dumps(manifest, indent=2, sort_keys=True) + "\n", encoding="utf-8"
        )
        staging.rename(output)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repo", type=Path, help="local Git source repository")
    parser.add_argument("pot", type=Path, help="generated po/git.pot")
    parser.add_argument("output", type=Path, help="new snapshot directory")
    args = parser.parse_args()
    try:
        write_snapshot(args.repo, args.pot, args.output)
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"freeze: {error}\n")
