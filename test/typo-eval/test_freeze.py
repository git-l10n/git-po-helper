import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from freeze import git, write_snapshot


class FreezeTests(unittest.TestCase):
    def test_snapshot(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp)
            git(repo, "init", "-q")
            (repo / "po").mkdir()
            source = repo / "po" / "bg.po"
            source.write_bytes(b"committed")
            (repo / "command-list.txt").write_bytes(b"git-am")
            git(repo, "add", ".")
            git(repo, "-c", "user.name=Test", "-c", "user.email=test@example.org",
                "commit", "-qm", "corpus")
            revision = git(repo, "rev-parse", "HEAD").decode().strip()
            source.write_bytes(b"working tree")
            hashes = {"bg.po": hashlib.sha256(source.read_bytes()).hexdigest()}

            def freeze(name):
                write_snapshot(repo, source.parent, repo / name, revision, ["bg"], hashes)

            freeze("one")
            freeze("two")
            first = repo / "one"
            self.assertEqual((first / "manifest.json").read_bytes(),
                             (repo / "two/manifest.json").read_bytes())
            self.assertEqual((first / "reference/po/bg.po").read_bytes(), b"working tree")
            self.assertEqual((first / "fixed/po/bg.po").read_bytes(), b"committed")
            files = json.loads((first / "manifest.json").read_text())["files"]
            self.assertEqual(files["fixed/po/bg.po"]["blob"],
                             git(repo, "rev-parse", "HEAD:po/bg.po").decode().strip())
            source.write_bytes(b"drift")
            with self.assertRaisesRegex(ValueError, "SHA-256 mismatch for bg.po"):
                freeze("broken")
            source.unlink()
            with self.assertRaises(FileNotFoundError):
                freeze("broken")
            self.assertFalse((repo / "broken").exists())


if __name__ == "__main__":
    unittest.main()
