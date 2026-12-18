"""Inventory signed Git commits or generate an SSH allowed signers file."""

import argparse
import collections
import csv
import os
import re
import subprocess
import sys
import tempfile
from contextlib import contextmanager
from pathlib import Path

HERE = Path(__file__).resolve().parent
SSH_HEADER = b"-----BEGIN SSH SIGNATURE-----"
PGP_HEADER = b"-----BEGIN PGP SIGNATURE-----"


def git(repo, *args):
    return subprocess.check_output(["git", "-C", repo, *args])


@contextmanager
def output_file(path):
    """Publish the result only after a successful scan."""
    if path == Path("-"):
        yield sys.stdout
        return
    if path.exists() and not path.is_file():
        raise ValueError(f"output must be a regular file: {path}")
    stream = tempfile.NamedTemporaryFile(
        mode="w", encoding="utf-8", dir=path.parent, delete=False
    )
    tmp = Path(stream.name)
    try:
        with stream:
            yield stream
        tmp.replace(path)
    finally:
        tmp.unlink(missing_ok=True)


def signature(raw):
    """Return the unfolded signature and the exact signed commit bytes."""
    headers = raw.split(b"\n\n", 1)[0] + b"\n"
    match = re.search(rb"^gpgsig(?:-sha256)? (.*(?:\n .*)*)\n", headers, re.M)
    if not match:
        return b"", raw
    armor = match[1].replace(b"\n ", b"\n") + b"\n"
    return armor, raw[: match.start()] + raw[match.end() :]


def ssh_key(armor, payload):
    if not armor.startswith(SSH_HEADER):
        raise ValueError("no SSH signature")
    with tempfile.NamedTemporaryFile() as sig:
        sig.write(armor)
        sig.flush()
        return subprocess.check_output(
            [
                "ssh-keygen",
                "-q",
                "-Y",
                "check-novalidate",
                "-O",
                "print-pubkey",
                "-n",
                "git",
                "-s",
                sig.name,
            ],
            input=payload,
        )


def ssh_fingerprint(key):
    result = subprocess.check_output(
        ["ssh-keygen", "-lf", "-", "-E", "sha256"], input=key
    )
    return result.split()[1].decode("ascii")


def allowed_signers():
    """Validate all mappings before emitting any trust entries."""
    entries = []
    seen = set()
    with (HERE / "ssh.tsv").open(encoding="utf-8") as source:
        rows = csv.reader(source, delimiter="\t", quoting=csv.QUOTE_NONE)
        if next(rows, None) != ["principals", "fingerprint", "key_file"]:
            raise ValueError("invalid ssh.tsv header")
        for row in rows:
            location = f"ssh.tsv:{rows.line_num}"
            if len(row) != 3:
                raise ValueError(f"{location}: expected three fields")
            principals, expected, name = row
            for address in principals.split(","):
                if not re.fullmatch(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+", address):
                    raise ValueError(f"{location}: invalid SSH principal {address!r}")
            path = HERE / "keys" / name
            if path.name != name or path.suffix != ".pub" or path.is_symlink():
                raise ValueError(f"{location}: invalid SSH key filename")
            if not path.is_file():
                raise ValueError(f"{location}: missing SSH key {name}")
            lines = path.read_bytes().splitlines()
            if len(lines) != 1 or len(lines[0].split()) < 2:
                raise ValueError(f"{location}: expected one SSH public key in {name}")
            key = b" ".join(lines[0].split()[:2])
            try:
                fingerprint = ssh_fingerprint(key + b"\n")
            except subprocess.CalledProcessError as exc:
                raise ValueError(
                    f"{location}: invalid SSH public key in {name}"
                ) from exc
            if fingerprint != expected:
                raise ValueError(f"{location}: fingerprint mismatch for {name}")
            if fingerprint in seen:
                raise ValueError(f"{location}: duplicate SSH key {fingerprint}")
            seen.add(fingerprint)
            entries.append(f'{principals} namespaces="git" {key.decode("ascii")}\n')
    if not entries:
        raise ValueError("ssh.tsv contains no signers")
    return "".join(entries)


def pgp_issuer(armor):
    packets = subprocess.check_output(
        ["gpg", "--batch", "--list-packets"],
        input=armor,
        env=dict(os.environ, LC_ALL="C"),
    )
    fp = re.search(rb"issuer fpr v\d+ ([0-9A-F]{40,64})\)", packets)
    key = re.search(rb"keyid ([0-9A-F]{16})\b", packets)
    if not fp and not key:
        raise ValueError("unknown OpenPGP issuer")
    return (fp or key)[1].decode("ascii")


def read_commit(batch, oid):
    batch.stdin.write(oid.encode() + b"\n")
    batch.stdin.flush()
    name, kind, size = batch.stdout.readline().split()
    if name.decode() != oid or kind != b"commit":
        raise ValueError("unexpected object")
    raw = batch.stdout.read(int(size))
    if batch.stdout.read(1) != b"\n":
        raise ValueError("incomplete object")
    return raw


def verify_pgp(repo, oid, author, issuer, archive, work):
    """Use only the author's archived certificates, never the user's keyring."""
    if not author or "/" in author or "\\" in author:
        raise ValueError("unsafe author filename")
    key = HERE / "keys" / (author + ".asc")
    if issuer not in archive or not key.is_file() or key.is_symlink():
        raise ValueError("missing issuer or public key for " + author)
    expected = archive[issuer]
    home = work / key.name
    env = dict(os.environ, GNUPGHOME=str(home), LC_ALL="C")
    if not home.exists():
        home.mkdir(mode=0o700)
        subprocess.run(
            ["gpg", "--batch", "--no-autostart", "--quiet", "--import", key],
            env=env,
            stderr=subprocess.PIPE,
            check=True,
        )
    result = subprocess.run(
        ["git", "-C", repo, "-c", "gpg.program=gpg", "verify-commit", "--raw", oid],
        env=env,
        stderr=subprocess.PIPE,
        check=True,
    )
    status = [
        line.split()[1:]
        for line in result.stderr.decode(errors="replace").splitlines()
        if line.startswith("[GNUPG:] ")
    ]
    valid = [s for s in status if s[0] == "VALIDSIG"]
    if len(valid) != 1 or len(valid[0]) < 11:
        raise ValueError("missing or ambiguous VALIDSIG")
    signer, primary = valid[0][1], valid[0][10]
    if (
        signer != expected["signing_fingerprint"]
        or not signer.endswith(issuer)
        or primary != expected["primary_fingerprint"]
    ):
        raise ValueError("signing or primary fingerprint mismatch")
    codes = {s[0] for s in status}
    if codes.intersection({"BADSIG", "ERRSIG", "REVKEYSIG", "EXPSIG", "NO_PUBKEY"}):
        raise ValueError("unacceptable signature status")
    if "EXPKEYSIG" in codes:
        return key.name, "EXPKEYSIG"
    if "GOODSIG" not in codes:
        raise ValueError("missing GOODSIG")
    return key.name, "GOODSIG"


def inventory(repo, paths, output, work=None):
    fmt = "%H%x09%cs%x09%an%x09%ae%x09%cn%x09%ce"
    rows = (
        git(
            repo,
            "log",
            "--no-color",
            "--no-merges",
            "--no-show-signature",
            "--format=" + fmt,
            "--end-of-options",
            os.environ.get("REV", "HEAD"),
            "--",
            *paths,
        )
        .decode()
        .splitlines()
    )
    counts = collections.Counter()
    header = "commit\tcommitter_date\tauthor\tauthor_email\tcommitter\tcommitter_email\tissuer\tformat"
    if work:
        with (HERE / "openpgp.tsv").open(encoding="utf-8") as source:
            archive = {r["issuer"]: r for r in csv.DictReader(source, delimiter="\t")}
        ssh_keys = {
            ssh_fingerprint(p.read_bytes()): p.name
            for p in (HERE / "keys").glob("*.pub")
        }
        header += "\tkey_file\tstatus"
    print(header, file=output)
    with subprocess.Popen(
        ["git", "-C", repo, "cat-file", "--batch"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
    ) as batch:
        for row in rows:
            oid = row.split("\t", 1)[0]
            try:
                if row.count("\t") != 5:
                    raise ValueError("unexpected metadata columns")
                armor, payload = signature(read_commit(batch, oid))
                if not armor:
                    counts["unsigned"] += 1
                    continue
                extra = ()
                if armor.startswith(SSH_HEADER):
                    kind, issuer = "SSH", ssh_fingerprint(ssh_key(armor, payload))
                    if work:
                        if issuer not in ssh_keys:
                            raise ValueError("no archived SSH key for " + issuer)
                        extra = ssh_keys[issuer], "SSH_VALID"
                elif armor.startswith(PGP_HEADER):
                    kind, issuer = "OpenPGP", pgp_issuer(armor)
                    if work:
                        extra = verify_pgp(
                            repo, oid, row.split("\t")[2], issuer, archive, work
                        )
                else:
                    raise ValueError("unknown signature format")
            except subprocess.CalledProcessError as exc:
                if exc.stderr:
                    sys.stderr.buffer.write(exc.stderr)
                raise SystemExit(f"{oid}: {exc}") from exc
            except ValueError as exc:
                raise SystemExit(f"{oid}: {exc}") from exc
            counts[kind] += 1
            print(row, issuer, kind, *extra, sep="\t", file=output)
    if batch.returncode:
        raise SystemExit("git cat-file failed")
    print(len(rows), dict(counts), file=sys.stderr)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--repo",
        type=Path,
        default=Path("."),
        metavar="REPO_DIR",
        help="Git repository to scan (default: current directory)",
    )
    parser.add_argument(
        "-o",
        "--output",
        type=Path,
        default=Path("-"),
        metavar="OUTPUT",
        help="write the inventory, public key or allowed signers to OUTPUT (default: stdout)",
    )
    parser.add_argument(
        "paths",
        nargs="*",
        metavar="PATH",
        help="optional Git pathspecs relative to REPO_DIR (default: all paths)",
    )
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--allowed-signers",
        action="store_true",
        help="generate OpenSSH allowed signers from ssh.tsv and keys/*.pub",
    )
    mode.add_argument(
        "--ssh-key", metavar="OID", help="print one embedded SSH public key"
    )
    mode.add_argument(
        "--verify",
        action="store_true",
        help="check archived keys and append key file and status",
    )
    args = parser.parse_args()
    if args.ssh_key is not None and args.paths:
        parser.error("path filters cannot be used with --ssh-key")
    if args.allowed_signers and args.paths:
        parser.error("path filters cannot be used with --allowed-signers")
    try:
        with output_file(args.output) as output:
            if args.allowed_signers:
                output.write(allowed_signers())
            elif args.ssh_key is not None:
                oid = git(
                    args.repo,
                    "rev-parse",
                    "--verify",
                    "--end-of-options",
                    args.ssh_key + "^{commit}",
                ).strip()
                raw = git(args.repo, "cat-file", "commit", oid)
                output.write(ssh_key(*signature(raw)).decode("ascii"))
            elif args.verify:
                with tempfile.TemporaryDirectory() as work:
                    os.environ["GNUPGHOME"] = work
                    inventory(args.repo, args.paths, output, Path(work))
            else:
                inventory(args.repo, args.paths, output)
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        parser.exit(1, f"{parser.prog}: {exc}\n")


if __name__ == "__main__":
    main()
