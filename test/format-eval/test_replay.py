import hashlib
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import freeze
import replay


class ReplayTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        (self.root / "po").mkdir()
        self.po = self.root / "po/fr.po"
        files = {}
        for name in ("po/fr.po", "po/git.pot", "original.pot"):
            (self.root / name).write_bytes(b"x")
            files[name] = {"sha256": freeze.digest(b"x")}
        files["po/fr.po"]["blob"] = hashlib.sha1(b"blob 1\0x").hexdigest()
        self.manifest = self.root / "manifest.json"
        self.manifest.write_text(json.dumps({
            "baseline": freeze.BASELINE, "revision": freeze.REVISION, "files": files,
        }))
        self.enterContext(patch.multiple(freeze, LOCALES=["fr"], REFERENCE=freeze.digest(b"x")))
        self.enterContext(patch.dict(os.environ, PATH=f"{self.root}:/unused"))
        self.script("msgfmt", "echo mock")

    def script(self, name, body):
        path = self.root / name
        path.write_text("#!/bin/sh\n" + body)
        path.chmod(0o755)
        return path

    def test_replay(self):
        helper = self.script("helper", """echo "$PWD $PATH $*"
cat po/fr.po po/git.pot >&2
echo changed >po/fr.po
exit 1""")
        report, code = replay.replay(helper, helper, self.root)
        self.assertEqual(code, 0)
        self.assertEqual(report["msgfmt"], "mock")
        for mode in ("default", "git"):
            run = report["runs"][mode]
            self.assertTrue(run["equal"])
            self.assertNotEqual(run["base"]["stdout"], run["candidate"]["stdout"])
            for side in ("base", "candidate"):
                result = run[side]
                self.assertIn(f"{self.root}:/usr/bin:/bin ", result["stdout"])
                self.assertEqual("--policy=git-l10n" in result["stdout"], mode == "git")
                self.assertEqual(result["stderr"], "xx")
                self.assertEqual(result["status"], "reject")
        self.assertEqual(self.po.read_bytes(), b"x")

    def test_differences_and_errors(self):
        base = self.script("base", "exit 0")
        for body, status in (("echo out", "pass"), ("echo err >&2", "pass"), ("exit 1", "reject"),
                             ("exit 2", "error"), ("kill -TERM $$", "error"), (None, "error")):
            with self.subTest(body=body):
                candidate = self.script("other", body) if body else self.root / "missing"
                report, code = replay.replay(base, candidate, self.root)
                self.assertEqual(code, 2 if status == "error" else 0)
                for mode in ("default", "git"):
                    run = report["runs"][mode]
                    self.assertFalse(run["equal"])
                    self.assertEqual(run["candidate"]["status"], status)
                    self.assertEqual(run["base"]["status"], "pass")

    def test_missing_gettext(self):
        (self.root / "msgfmt").unlink()
        with self.assertRaisesRegex(ValueError, "missing msgfmt"):
            replay.replay(self.root, self.root, self.root)

    def test_tamper(self):
        self.po.write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "SHA-256"):
            replay.verify(self.root)
        self.manifest.unlink()
        with self.assertRaises(FileNotFoundError):
            replay.verify(self.root)


if __name__ == "__main__":
    unittest.main()
