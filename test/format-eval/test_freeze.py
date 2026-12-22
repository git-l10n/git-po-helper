import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import freeze

DATE = b'"POT-Creation-Date: test\\n"'
RAW = b'msgid ""\nmsgstr ""\n' + DATE + b"\n\n" + DATE
EXPECTED = RAW.replace(b"test", b"2026-12-04 15:08+0800", 1)


class FreezeTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.pot = self.repo / "git.pot"
        self.pot.write_bytes(RAW)

    def git(self, *args):
        return subprocess.check_output(["git", "-C", str(self.repo), *args]).decode().strip()

    def snapshot(self, out):
        freeze.write_snapshot(self.repo, self.pot, out, "HEAD", ["fr"],
                              hashlib.sha256(EXPECTED).hexdigest())

    @patch("freeze.tool_versions", return_value={"git": "test"})
    def test_rebuild(self, versions):
        self.git("init", "-q")
        po = self.repo / "po/fr.po"
        po.parent.mkdir()
        po.write_bytes(b"original")
        self.git("add", "po")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.com",
                 "commit", "--no-gpg-sign", "-qm", "catalog")
        po.write_bytes(b"dirty")
        first = self.repo / "first"
        second = self.repo / "second"
        self.snapshot(first)
        self.snapshot(second)
        with self.assertRaisesRegex(ValueError, "already exists"):
            self.snapshot(first)
        raw = (first / "manifest.json").read_bytes()
        self.assertEqual(raw, (second / "manifest.json").read_bytes())
        manifest = json.loads(raw)
        self.assertEqual(manifest["tools"], versions.return_value)
        files = manifest["files"]
        self.assertEqual(files["po/fr.po"]["blob"], self.git("rev-parse", "HEAD:po/fr.po"))
        for name, data in {"po/fr.po": b"original", "po/git.pot": EXPECTED,
                           "original.pot": RAW}.items():
            self.assertEqual(files[name]["sha256"], hashlib.sha256(data).hexdigest())
            for out in (first, second):
                self.assertEqual((out / name).read_bytes(), data)

    def test_mismatch(self):
        self.pot.write_bytes(RAW + b"changed")
        out = self.repo / "bad"
        with self.assertRaisesRegex(ValueError, "SHA-256 mismatch"):
            self.snapshot(out)
        self.assertFalse(out.exists())


if __name__ == "__main__":
    unittest.main()
