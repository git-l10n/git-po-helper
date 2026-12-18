# Find and verify OpenPGP and SSH signatures in Git history

## Find signed commits

Run [inventory.py](inventory.py) from the git-po-helper root with
Python 3.11+, Git, GnuPG and OpenSSH (`ssh-keygen -Y check-novalidate`
with `-O print-pubkey`). Set `repo` to a working tree or bare repository.

Run each parenthesized block in full. It sets `GNUPGHOME` inside a
subshell so even packet inspection uses a temporary keyring, trust
database and GnuPG user configuration. The exit trap removes the
directory on success or failure. Your shell keeps its original
`GNUPGHOME`, including when it was unset.

```sh
repo=/path/to/project
inventory=contrib/gpg/commits.tsv
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    python3 contrib/gpg/inventory.py --repo "$repo" -o "$inventory"
)
```

The script scans non-merge commits reachable from `HEAD` across all
paths. It writes one row per OpenPGP (GPG) or SSH signature, skipping
unsigned commits. No archived public keys are needed for discovery.

To limit the scan, supply Git pathspecs after `--` or set `REV` to a
revision or range. For example, to look only at Git translation changes,
run this instead of the full scan, keeping the same `inventory` variable.

```sh
repo=/path/to/git-po
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    REV=HEAD python3 contrib/gpg/inventory.py --repo "$repo" -o "$inventory" -- po/
)
```

`--repo` defaults to the current directory. Paths after `--` are relative
to the selected directory. The output path is relative to the caller's
working directory. Omit `-o` (`--output`) or use `-o -` for stdout.
Counts and diagnostics go to stderr. A failed scan leaves an existing
output file unchanged. Check the exit status before using the results.

## Explore the generated inventory

`contrib/gpg/commits.tsv` is an example output path. Git ignores this
local file. Generate it with the previous step and keep `repo` and
`inventory` set in the same shell. The rows depend on the repository,
revision and paths you selected.

```sh
# Show the header and a few rows from your scan.
head -n 5 "$inventory"

# List commit IDs by signature format.
awk -F '\t' '$8 == "OpenPGP" {print $1}' "$inventory"
awk -F '\t' '$8 == "SSH" {print $1}' "$inventory"

# Count signatures by format and raw committer identity.
awk -F '\t' 'NR > 1 {print $8, $5 " <" $6 ">"}' "$inventory" |
    sort | uniq -c | sort -nr
```

The first six fields give the commit ID, committer date, author name
and email, and committer name and email, without mailmap rewriting.
The last two fields describe the signature.

| `format` (column 8) | `issuer` (column 7) | What the scan checks |
| --- | --- | --- |
| `OpenPGP` | Signing fingerprint or long key ID | Reads the signature packet with `gpg --list-packets`. Verification requires a public certificate. |
| `SSH` | SHA-256 fingerprint | Checks the signed payload using the embedded public key. |

An invalid SSH signature or unsupported signature format stops the scan.
Neither an issuer ID nor an embedded key proves the signer's identity.

## Verify signed commits against archived keys

Use `--verify` when the [keys](keys/) and [OpenPGP issuer mappings](openpgp.tsv)
cover the selected history. Repeat the same revision and path selection
as the discovery scan. For example, for the translation scan above, write
the verification results to a separate temporary file.

```sh
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    REV=HEAD python3 contrib/gpg/inventory.py --repo "$repo" --verify \
        -o "$work/verified.tsv" -- po/ &&
        awk -F '\t' 'NR > 1 {print $10}' "$work/verified.tsv" | sort | uniq -c
)
```

The script rescans the repository and appends two fields to each output
row, `key_file` and `status`. It creates a temporary GnuPG home per
author file and checks both full fingerprints in `VALIDSIG` against
`openpgp.tsv`. For SSH it matches the embedded key fingerprint against
the archived public keys.

| Status | Meaning |
| --- | --- |
| `GOODSIG` | Valid OpenPGP signature without a key expiration warning |
| `EXPKEYSIG` | Valid signature made with a now-expired key. Review the signing date and key expiration before relying on it. |
| `SSH_VALID` | Valid SSH signature matching an archived public key |

Missing keys, fingerprint mismatches and verification failures stop the
run with a nonzero exit status. The script accepts `EXPKEYSIG` for
historical review. See the [GnuPG status definitions](https://github.com/gpg/gnupg/blob/master/doc/DETAILS).

## Verify one OpenPGP commit in a temporary keyring

Run this standalone example from the git-po-helper root. Replace
`repo` with your checkout and `oid` with an OpenPGP-signed commit.
The subshell shares a temporary [GnuPG home](https://www.gnupg.org/documentation/manuals/gnupg/GPG-Configuration-Options.html)
between the import and [git verify-commit](https://git-scm.com/docs/git-verify-commit).
This isolates the keyring, trust database and user configuration. Using `--keyring`
alone would add a keyring to the default search list.

```sh
(
    repo=/path/to/git-po
    oid=OPENPGP_COMMIT_ID
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    gpg --batch --no-autostart --import contrib/gpg/keys/*.asc || exit 1
    git -C "$repo" -c gpg.openpgp.program=gpg verify-commit --raw "$oid"
)
```

The subshell removes the temporary directory on exit and leaves the
parent shell's `GNUPGHOME` unchanged. To limit the import to one
signer, replace the glob with the appropriate quoted `.asc` path.
Check the exit status and compare the `VALIDSIG` fingerprints on stderr
with independently confirmed fingerprints. An isolated keyring may
report `TRUST_UNDEFINED` even for a valid signature. Importing a key
does not establish its owner's identity. SSH `.pub` files use the
[separate SSH workflow](#obtain-and-verify-ssh-signing-keys).

## Optional: import public keys into your personal keyring

Use this workflow if you want future Git commands to recognize these
keys. Run it outside the temporary subshells above. First check that
GnuPG is using your intended personal home (usually `~/.gnupg`).

```sh
gpgconf --list-dirs homedir
gpg --show-keys --with-fingerprint --with-subkey-fingerprint contrib/gpg/keys/*.asc
```

The next command **permanently updates your personal keyring**. GnuPG
merges duplicate certificates. To import one certificate file, replace
the glob with its quoted path. SSH `.pub` files are handled separately.

```sh
gpg --import contrib/gpg/keys/*.asc
```

### Certify a verified identity locally

A good signature with unknown validity means that the signature checks
out but GnuPG lacks a trusted link between the key and the claimed
identity. Confirm the **full primary fingerprint** and the exact user ID
with the signer through an independent channel. The archive alone cannot
establish ownership. Skip certification if you cannot confirm the link.

List your own secret keys and choose a primary key with certification
capability (`C`). Inspect the target certificate before signing it.

```sh
gpg --list-secret-keys --with-fingerprint
target=BB882270129B2FF024846FA0D5E720BCBF7807B2
gpg --list-keys --with-fingerprint --with-subkey-fingerprint "$target"
```

For example, after confirming the identity below, replace the placeholder
with **your own** primary fingerprint. The leading `=` selects exactly
one user ID. [GnuPG's local certification](https://www.gnupg.org/documentation/manuals/gnupg/OpenPGP-Key-Management.html)
is non-exportable by default and applies to that identity across commits.

```sh
my_fpr=YOUR_PRIMARY_FINGERPRINT
gpg --local-user "$my_fpr" --quick-lsign-key "$target" \
    '=Emir SARI (Kişisel) <emir_sari@icloud.com>'
```

For several keys, review each primary fingerprint and user ID separately.
Use `gpg --local-user "$my_fpr" --lsign-key "$target"` for interactive
selection. Decline any unconfirmed identities. Leave expired keys available
for historical checks. Avoid assigning ultimate ownertrust to contributors.
Ownertrust controls how much you rely on their certification of other keys.

### Check the result

Set `repo` to your checkout and choose a matching commit from the scan.

```sh
oid=OPENPGP_COMMIT_ID
gpg --check-trustdb
git -C "$repo" verify-commit "$oid"
git -C "$repo" log -1 --format='%G? %h %GS %GP' "$oid"
```

With the default trust model and a trusted personal certification key,
expect `G` for a valid signature. [Git's signature status](https://git-scm.com/docs/pretty-formats)
uses `U` for unknown validity and `Y` for a signature made by an expired
key. The isolated `inventory.py --verify` workflow continues to use the
archive independently of your personal certifications.

## Inspect an OpenPGP signature

This example extracts the first OpenPGP signature from the scan for
packet inspection. Skip it if the scan found no OpenPGP commits.

```sh
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    oid=$(awk -F '\t' '$8 == "OpenPGP" {print $1; exit}' "$inventory")
    test -n "$oid" || exit 1
    git -C "$repo" cat-file commit "$oid" |
        sed -n '/^gpgsig -----BEGIN PGP SIGNATURE-----$/,/^ -----END PGP SIGNATURE-----$/p' |
        sed '1s/^gpgsig //;s/^ //' >"$work/$oid.asc"
    gpg --list-packets "$work/$oid.asc"
)
```

## OpenPGP key sources and maintenance

Choose one source for a candidate certificate. Capture the public
certificate in a local file so you can inspect it again after the
temporary keyring is removed. Keep `candidate`, `repo` and `oid` in
the same shell. Set `oid` to an OpenPGP commit ID from your scan.

```sh
oid=OPENPGP_COMMIT_ID
candidate=$(mktemp)
```

Check that `mktemp` succeeded before continuing. For GitHub commits,
replace `OWNER/REPOSITORY` and check the committer's account using an
authenticated GitHub CLI. Confirm the account independently.

```sh
project=OWNER/REPOSITORY
login=$(gh api "repos/$project/commits/$oid" --jq '.committer.login // empty') &&
    test -n "$login" &&
    curl -fsSL "https://github.com/$login.gpg" -o "$candidate"
```

Alternatively, use GitHub's [GPG keys API](https://docs.github.com/en/rest/users/gpg-keys#list-gpg-keys-for-a-user)
with a confirmed login. The `raw_key` field contains the armored
certificate. The `public_key` field alone is insufficient.

```sh
login=USERNAME
gh api --paginate "users/$login/gpg_keys" \
    --jq '.[] | .raw_key // empty' >"$candidate" && test -s "$candidate"
```

You can also ask the signer for their public certificate or use a
[key server](https://keys.openpgp.org/about/usage/) or
[Web Key Directory](https://www.gnupg.org/documentation/manuals/gnupg/Operational-GPG-Commands.html).
The example below contacts the key server. To use WKD, replace the
retrieval command with the commented alternative. Only the public
certificate leaves the temporary home.

```sh
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    primary=FULL_PRIMARY_FINGERPRINT
    gpg --keyserver hkps://keys.openpgp.org --recv-keys "$primary" || exit 1
    # gpg --auto-key-locate clear,wkd --locate-external-keys signer@example.org || exit 1
    gpg --armor --export "$primary" >"$candidate" && test -s "$candidate"
)
```

### Preserve historical signing subkeys

The Ubuntu keyserver supplied newer self-signatures for Alessandro
Menti's certificate, also present on [Keybase](https://keybase.io/alessandromenti).
Its signing subkey ends in `467AC0B4D6A6F336`. One of Yi-Jyun Pan's
signing keys is also a subkey (`16A30434F751BDCC`). Preserve historical
subkeys when exporting. In particular, GnuPG 2.5.19 removed Menti's
expired signing subkey with `--export-options export-minimal`.

For future additions:

1. Collect distinct issuers from column 7 of the OpenPGP rows.
   Fetch each candidate once. Ask the signer for an
   armored public certificate or
   use their published key, WKD or a [key server](https://keys.openpgp.org/about/usage/).
   A signing subkey lookup may fail. In that case request the complete
   certificate from the signer, including the historical subkey.
2. Confirm the **full primary fingerprint** through an independent
   channel with the signer. Check that the signing fingerprint belongs
   to that certificate. Inspect expiry and revocation information. Do
   not grant ownertrust based on a name, email, key ID or successful
   download. Leave unresolved candidates out of the repository.
3. Verify every matching commit using the procedure below. Record the
   verified primary and signing fingerprints, source, verification date
   and any exceptions alongside the reviewed key before publishing it.
4. Save public-only ASCII armor as `contrib/gpg/keys/<Author Name>.asc`,
   preserving spaces, case and accents from column 3. Review names
   manually as filenames. Never use untrusted input as a path. For
   conflicting names use separate primary-fingerprint directories.
   If an author has multiple verified certificates, export their primary
   fingerprints together into that author's file. Retain both raw name
   variants for Yi-Jyun Pan and pan93412. Deduplicate imports by fingerprint.

Filenames index **authors**. A different person or a platform may have
signed the commit. For example, `Carmine Zaccagnino.asc` contains
Alessandro Menti's certificate and `Alex Henrie.asc` contains a GitHub
web signing certificate.

For GitHub's historical key ID `4AEE18F83AFDEB23`, the
certificate from [web-flow](https://github.com/web-flow.gpg) and the
[Ubuntu keyserver](https://keyserver.ubuntu.com/pks/lookup?op=get&search=0x4AEE18F83AFDEB23)
both yield `5DE3E0509C47EA3CF04A42D34AEE18F83AFDEB23`. Verification
requires this full fingerprint. GitHub [rotated its signing key](https://github.blog/news-insights/company-news/rotating-credentials-for-github-com-and-new-ghes-patches/).
This is a platform signature, not a personal signature by Alex Henrie.

## Inspect, verify and export a candidate

Use the public certificate from the previous step or set `candidate`
to a file supplied by the signer. Each run starts with an empty keyring.
Import and verify in the same subshell so Git can find the imported key.

```sh
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    test -s "$candidate" || exit 1
    gpg --show-keys --with-fingerprint --with-subkey-fingerprint "$candidate" || exit 1
    gpg --batch --no-autostart --import "$candidate" || exit 1
    git -C "$repo" -c gpg.openpgp.program=gpg verify-commit --raw "$oid"
)
```

Check the exit status and compare the `VALIDSIG` signing fingerprint
with the issuer from your scan. Confirm the full primary fingerprint
independently with the signer. If a historical signing subkey is missing,
request the complete certificate and revocation information.

After verifying all matching commits, replace the primary fingerprint
and author filename below. Import the candidate again in a fresh
temporary home and export only the selected public certificate.
Review existing files separately. The example avoids overwriting them.

```sh
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    export GNUPGHOME="$work"
    primary=FULL_PRIMARY_FINGERPRINT
    dest='contrib/gpg/keys/Author Name.asc'
    gpg --batch --no-autostart --import "$candidate" || exit 1
    gpg --armor --export "$primary" >"$work/public.asc" || exit 1
    test -s "$work/public.asc" || exit 1
    gpg --show-keys --with-subkey-fingerprint "$work/public.asc" &&
        cp -n "$work/public.asc" "$dest"
)
```

If you created the temporary candidate with `mktemp`, remove it with
`rm -- "$candidate"` when finished. Use only [GnuPG public key export](https://www.gnupg.org/documentation/manuals/gnupg/Operational-GPG-Commands.html).
Never copy keyrings, private keys or trust databases into this directory.

## Obtain and verify SSH signing keys

### Extract the embedded key offline

Run from the helper root. The `--ssh-key` option extracts a single
commit's SSH signature and reconstructs the original signed bytes.
[`ssh-keygen`](https://man.openbsd.org/ssh-keygen) checks the signature
in the Git namespace and prints a public key in OpenSSH format.
A non-SSH commit or invalid signature produces a nonzero exit status.

```sh
work=$(mktemp -d) || exit 1
oid=$(awk -F '\t' '$8 == "SSH" {print $1; exit}' "$inventory")
test -n "$oid" &&
    python3 contrib/gpg/inventory.py --repo "$repo" --ssh-key "$oid" -o "$work/candidate.pub" &&
    ssh-keygen -lf "$work/candidate.pub" -E sha256
```

If the scan found no SSH rows, skip the remaining SSH examples.

### Generate an SSH allowed signers file

If Git reports that `gpg.ssh.allowedSignersFile` must be configured
and exist, give it an [OpenSSH allowed signers file](https://man.openbsd.org/ssh-keygen#ALLOWED_SIGNERS).
A bare `.pub` file lacks the principal that identifies the signer.
SSH keys do not use the GnuPG keyring.

[ssh.tsv](ssh.tsv) maps signer addresses to archived keys. Review the
addresses and independently confirm the fingerprints before trusting
the generated file. The script checks consistency with the archive.
It cannot establish who controls a key, and Git does not enforce a
match between the principal and the commit's author or committer.

From the helper root, preview the output or write it to a local file.

```sh
python3 contrib/gpg/inventory.py --allowed-signers
signers="$PWD/contrib/gpg/allowed_signers"
python3 contrib/gpg/inventory.py --allowed-signers -o "$signers"
```

Generation reads only `ssh.tsv` and the referenced public keys. It
requires no repository scan. Git ignores the generated file. Check
the exit status before using it. On failure any previous file remains
in place. The separate `--verify` scan checks embedded SSH keys against
the archive without changing Git's trust settings.

Use one tab-separated row per distinct public key in `ssh.tsv`.

| Field | Value |
| --- | --- |
| `principals` | A signer's email address or comma-separated aliases without spaces or wildcards |
| `fingerprint` | Full SHA-256 fingerprint from `ssh-keygen -lf "contrib/gpg/keys/Author Name.pub" -E sha256` |
| `key_file` | Filename under `keys/` containing one OpenSSH public key |

For multiple people, add a row for each key. A signer rotating keys
can have multiple rows. Keep aliases for the same key on one row.
The generator verifies each fingerprint, rejects duplicate keys and
writes one line per key scoped to the Git namespace. For example,

```text
alice@example.org,alice@work.example namespaces="git" ssh-ed25519 AAAA...
bob@example.org namespaces="git" ssh-ed25519 AAAA...
```

### Verify SSH commits without changing Git configuration

Use an absolute path so that `git -C` can find the file. Set `repo`
and `inventory` as in the discovery scan. To verify one SSH commit,
use the ID extracted above.

```sh
git -C "$repo" -c gpg.ssh.allowedSignersFile="$signers" verify-commit "$oid"
```

To check every SSH row, including keys missing from the mapping, run

```sh
(
    work=$(mktemp -d) || exit 1
    trap 'rm -r -- "$work"' EXIT
    awk -F '\t' '$8 == "SSH" {print $1}' "$inventory" >"$work/ssh-commits" || exit 1
    test -s "$work/ssh-commits" || exit 1
    while read -r commit; do
        git -C "$repo" -c gpg.ssh.allowedSignersFile="$signers" \
            verify-commit -- "$commit" || exit 1
    done <"$work/ssh-commits"
)
```

### Configure a persistent SSH trust file

[Git trusts keys in the configured file](https://git-scm.com/docs/git-config#Documentation/git-config.txt-gpgsshallowedSignersFile).
Keep a reviewed copy outside the checkout so that pulling changes cannot
silently add trusted signers. Check for an existing setting first.

```sh
git -C "$repo" config --show-origin --get gpg.ssh.allowedSignersFile
```

If you already maintain a file, merge only the confirmed entries into
it. Otherwise, install a copy and choose **one** configuration scope.
The copy command leaves an existing file untouched.

```sh
trusted="$HOME/.config/git/allowed_signers"
mkdir -p "$HOME/.config/git" && cp -n "$signers" "$trusted"
```

For the selected repository only, run

```sh
git -C "$repo" config --local gpg.ssh.allowedSignersFile "$trusted"
```

For all repositories owned by the current user, run

```sh
git config --global gpg.ssh.allowedSignersFile "$trusted"
```

Check the effective setting and retry verification without `-c`.

```sh
git -C "$repo" config --show-origin --get gpg.ssh.allowedSignersFile
git -C "$repo" verify-commit "$oid"
git -C "$repo" log --no-merges --show-signature
```

### Compare with an independent source

Ask the signer for the public half of the signing key and confirm its
SHA-256 fingerprint separately. Alternatively, use GitHub's
[SSH signing keys API](https://docs.github.com/en/rest/users/ssh-signing-keys#list-ssh-signing-keys-for-a-user)
for their confirmed login. This also works when the installed OpenSSH
lacks `-O print-pubkey`. The ordinary SSH authentication key list
(`github.com/USERNAME.keys`) may differ from the signing keys.

```sh
login=USERNAME
gh api --paginate "users/$login/ssh_signing_keys" \
    --jq '.[].key' >"$work/github-signing.pub" &&
    test -s "$work/github-signing.pub" &&
    ssh-keygen -lf "$work/github-signing.pub" -E sha256
```

Compare fingerprints, including the full base64 suffix. If using the
API alone, copy only the independently confirmed public key line into
`$work/candidate.pub`. An empty result or mismatch leaves the signer
unconfirmed. Never request the private key.

### Verify with a confirmed identity

The embedded key establishes signature integrity. Only after confirming
who controls the key, bind it to that identity in a temporary
[allowed signers file](https://git-scm.com/docs/git-config#Documentation/git-config.txt-gpgsshallowedSignersFile).
Choose the confirmed signer's address as the principal, even if someone
else authored the commit. This example scopes the key to Git signatures
and the configuration to one command. SSH keys do not use `gpg --import`.

```sh
principal='signer@example.org'  # replace with the confirmed signer
printf '%s namespaces="git" %s\n' "$principal" "$(cat "$work/candidate.pub")" \
    >"$work/allowed_signers"
git -C "$repo" -c gpg.ssh.allowedSignersFile="$work/allowed_signers" \
    verify-commit "$oid"
```

For a new distinct key, save the single OpenSSH public key line
as `contrib/gpg/keys/<Author Name>.pub` and document the actual signer
for delegated commits. After confirming ownership, add the signer and
fingerprint to `ssh.tsv`. Regenerate the file and review changes before
updating any installed copy.
