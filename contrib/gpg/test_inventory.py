"""Exercise the inventory CLI against a temporary, unrelated repository."""

import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().with_name("inventory.py")


class InventoryTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.repo = self.root / "sample project"
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        self.env.pop("REV", None)
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
        self.run_cmd("git", "init", "-q", self.repo)
        self.run_cmd("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", "key")
        self.run_cmd(
            "git",
            "-C",
            self.repo,
            "-c",
            "user.name=Example User",
            "-c",
            "user.email=user@example.org",
            "-c",
            "gpg.format=ssh",
            "-c",
            f"user.signingkey={self.root / 'key'}",
            "commit",
            "--allow-empty",
            "-S",
            "-m",
            "signed root",
        )

    def run_cmd(self, *args, cwd=None, check=True):
        return subprocess.run(
            args, cwd=cwd or self.root, env=self.env, capture_output=True, check=check
        )

    def test_repo_output_and_paths(self):
        cli = [sys.executable, SCRIPT]
        default = self.run_cmd(*cli, cwd=self.repo)
        self.assertIn(b"\tSSH\n", default.stdout)
        self.assertIn(b"'SSH': 1", default.stderr)
        result = self.run_cmd(*cli, "--repo", self.repo.name, "-o", "my report.tsv")
        self.assertEqual(result.stdout, b"")
        self.assertEqual((self.root / "my report.tsv").read_bytes(), default.stdout)
        self.run_cmd("git", "clone", "--bare", self.repo, "bare.git")
        bare = self.run_cmd(*cli, "--repo", "bare.git")
        self.assertEqual(bare.stdout, default.stdout)
        filtered = self.run_cmd(*cli, "--repo", self.repo, "-o", "-", "--", "po")
        self.assertEqual(len(filtered.stdout.splitlines()), 1)

    def test_ssh_key_and_failed_scan(self):
        cli = [sys.executable, SCRIPT, "--repo", self.repo]
        dest = self.root / "public key"
        self.run_cmd(*cli, "--ssh-key", "HEAD", "--output", dest)
        expected = (self.root / "key.pub").read_bytes().split()[:2]
        self.assertEqual(dest.read_bytes().split(), expected)
        before = dest.read_bytes()
        failed = self.run_cmd(*cli, "--verify", "-o", dest, check=False)
        self.assertNotEqual(failed.returncode, 0)
        self.assertIn(b"no archived SSH key", failed.stderr)
        self.assertEqual(dest.read_bytes(), before)

    def signer_archive(self):
        script = self.root / "inventory.py"
        shutil.copyfile(SCRIPT, script)
        keys = self.root / "keys"
        keys.mkdir()
        shutil.copyfile(self.root / "key.pub", keys / "Example User.pub")
        self.run_cmd("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", "second")
        shutil.copyfile(self.root / "second.pub", keys / "Other.pub")
        rows = ["principals\tfingerprint\tkey_file\n"]
        for who, name in [
            ("user@example.org,alias@example.org", "Example User.pub"),
            ("other@example.org", "Other.pub"),
        ]:
            info = self.run_cmd("ssh-keygen", "-lf", keys / name, "-E", "sha256")
            rows.append(f"{who}\t{info.stdout.split()[1].decode()}\t{name}\n")
        (self.root / "ssh.tsv").write_text("".join(rows))
        return [sys.executable, script, "--allowed-signers"]

    def test_allowed_signers(self):
        cli = self.signer_archive()
        result = self.run_cmd(*cli)
        lines = result.stdout.splitlines()
        self.assertEqual(len(lines), 2)
        key = b" ".join((self.root / "key.pub").read_bytes().split()[:2])
        self.assertEqual(
            lines[0], b'user@example.org,alias@example.org namespaces="git" ' + key
        )
        self.assertTrue(lines[1].startswith(b'other@example.org namespaces="git" '))
        dest = self.root / "allowed_signers"
        self.assertEqual(self.run_cmd(*cli, "-o", dest).stdout, b"")
        self.assertEqual(dest.read_bytes(), result.stdout)
        self.run_cmd(
            "git",
            "-C",
            self.repo,
            "-c",
            f"gpg.ssh.allowedSignersFile={dest}",
            "verify-commit",
            "HEAD",
        )

    def test_invalid_signers_preserve_output(self):
        cli = self.signer_archive()
        mapping = self.root / "ssh.tsv"
        original = mapping.read_text()
        dest = self.root / "allowed_signers"
        dest.write_bytes(b"previous\n")
        for old, new, error in [
            ("Other.pub", "Example User.pub", b"fingerprint mismatch"),
            ("Other.pub", "../key.pub", b"invalid SSH key filename"),
            ("Other.pub", "Missing.pub", b"missing SSH key"),
            ("other@example.org", "*@example.org", b"invalid SSH principal"),
            ("", "", b"duplicate SSH key"),
        ]:
            with self.subTest(error=error):
                mapping.write_text(
                    original.replace(old, new)
                    if old
                    else original + original.splitlines()[-1]
                )
                failed = self.run_cmd(*cli, "-o", dest, check=False)
                self.assertNotEqual(failed.returncode, 0)
                self.assertIn(error, failed.stderr)
                self.assertEqual(dest.read_bytes(), b"previous\n")
        mapping.write_text(original)
        other = self.root / "keys/Other.pub"
        other.write_bytes(other.read_bytes() * 2)
        failed = self.run_cmd(*cli, check=False)
        self.assertNotEqual(failed.returncode, 0)
        self.assertEqual(failed.stdout, b"")
        self.assertIn(b"expected one SSH public key", failed.stderr)


if __name__ == "__main__":
    unittest.main()
