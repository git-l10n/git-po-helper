# Reading check-commits and check-po reports

Read the first line of each finding on standard error for the severity
and location. A commit ID identifies the change. A file label such as
`[fr.po@abc1234]` identifies the catalog and revision. In the synthetic
examples below, the indentation shows which details belong together.

## Two problems, one fix

```text
❌ Commit message body
    ERROR    commit 87d080c: line #3 ("Translate ...") is too long: 84 > 72
    ERROR    commit 87d080c: line #4 ("Update existing ...") is too long: 80 > 72
             Fix: Wrap the commit body at 72 characters.
```

Both lines need wrapping. The shared `Fix` applies to both errors.
The summary counts this as one failed commit. A subject over 72 columns
also produces a single length error, with the shorter recommended length
in its advice.

- `Reason` explains a rule. `Possible cause` suggests what to investigate.
- `Impact` explains the consequence, such as a skipped check.
- `Fix` and `Example` suggest changes. Review the commands and replace
  placeholders before running them. The checks do not rewrite commits.
- `Note` flags caveats. `See` points to further guidance.
- `Files` and `Commits` identify the affected items. When combining
  trivial translations, keep other contributors' work separate.

## Repeated warnings

These excerpts come from the same `git-po-helper check-commits` run.
The first visible OpenPGP key warning includes verification steps.

```text
⚠️ GPG signature
    WARNING  commit 87d080c: cannot verify signature, public key unavailable
             Impact: This environment cannot establish signature validity.
             Fix: Obtain the signer's public key from a trusted source.
                  Verify its fingerprint before importing it.
                    gpg --import <public-key-file>
                    git verify-commit 87d080c
```

A later occurrence gets a short reminder.

```text
⚠️ GPG signature
    WARNING  commit 7d37c25: cannot verify signature, public key unavailable
             Fix: Verify the signer's public key and retry verification.
```

The next invocation can show the full instructions again. Different
remedies or file-specific commands may need their own details.

A missing public key leaves the signature unverified and the warning
alone exits 0. A confirmed invalid signature is a violation (1).
A verifier failure that prevents a decision is an execution error (2).
A `Signed-off-by` trailer is a separate statement in the commit message.
Editing it does not install a key or verify a cryptographic signature.

## Reading a translation excerpt

In older output, each line of the text repeated the severity.

```text
    ERROR   [zh_CN.po]  >> msgid: one --verbose
    ERROR   [zh_CN.po]  two
    ERROR   [zh_CN.po]  >> msgstr: one --verbos
    ERROR   [zh_CN.po]  two
```

The same entry now groups the original text and translation below the
finding. Here the translation dropped the final `e` from `--verbose`.

```text
    ERROR   [zh_CN.po]  mismatched patterns: --verbos, --verbose
                        Source:
                          one --verbose
                          two
                        Translation:
                          one --verbos
                          two
                        Fix: Check whether the highlighted patterns changed unintentionally.
```

When several findings refer to the same translation form, they can share
one `Source` and `Translation` pair. Lines inside those blocks are text
from the catalog, even if they start with `ERROR`. For a specific field,
compare `Expected` with `Found`. For a pattern mismatch, check whether
localization explains the difference before editing.

## Visibility and exit status

In the commit examples above, default output, `-v` and `-q` show both the
body errors and key warnings. With `-qq`, the body errors and their fix
remain, and the key warnings disappear. All four runs exit 1.

`-q` hides ordinary INFO logs, including the separate notice about
skipped translation checks. `-qq` also hides ordinary warnings. Some
sections keep their original visibility even with `-qq`, including
subject length warnings, author/committer differences and PO pattern
and location reports.

| Option for an enabled check | Local default | GitHub Actions default | Explicit `none` |
| --- | --- | --- | --- |
| `--report-typos` | error | warn | No pattern report |
| `--report-file-locations` | error | error | INFO for a location violation, even with `-qq` |

Explicit options override the defaults. For these findings, `warn`
allows the check to pass and `error` fails it. Neither `none` nor
`warn` suppresses execution failures such as an unreadable index.
Use the [exit status](../README.md#exit-status) for automation.
Execution errors take precedence over violations.
