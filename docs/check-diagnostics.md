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

## Translation changes

For a complete two-dot range locally or on `pull_request` and
`pull_request_target`, the default Git policy uses one template for
both sides. Local runs use the configured POT source or an explicit
`--pot-file`. The `(base)` label identifies the unique merge base and
`(head)` identifies the final commit in the range. History counts
edits, including additions and deletions, separately from final losses.
Save the same numbered range report as Markdown with
`git-po-helper check-commits BASE..HEAD 2>report.md`. The command
keeps stdout free. Only a terminal receives ANSI styling. The PR
workflow wraps the report in a single collapsible section.

Level-three headings separate commit checks, file checks, translation
statistics, regressions and the summary. Empty sections are omitted.
Diagnostic groups use a bold label with one icon. Tables use spaces to
align column separators in the terminal, including the summary.
Standalone warnings and errors carry their own icon before the severity
label.

The default report lists net catalog changes by language. The columns
`Complete (base)` and `Complete (head)` count complete messages in the
shared template.
A new catalog shows `new`, an unavailable baseline shows `?`, and
dashes mark unavailable or inapplicable counts. Only comparable pairs
contribute to change totals. Warn counts new-fuzzy and now-source.
The regression table lists only affected languages. Each rule with
findings has a short explanation below the table. For example, if
the translation of `keep` changes from `зберегти` to `keep`, it counts
as Now-source. A translation that already matched the source at the
base does not trigger this warning. All losses and
plural reviews are displayed before warning examples. Each warning
rule shows up to five examples per language in template order.

Use `-v` for every example, full range IDs, individual msgfmt results,
tree reviews and per-catalog counters like these.

```text
Translation coverage (base): missing=0 fuzzy=4 empty=6 partial=0 complete=90 unknown=0 extra=0 rewritten=0
Translation coverage (head): missing=0 fuzzy=6 empty=4 partial=0 complete=90 unknown=0 extra=0 rewritten=0
Translation changes: added=3 removed=3 modified=0 unchanged=87
Translation regressions: lost=1 new-fuzzy=2 now-source=0
```

In this example three empty entries were completed. One complete
translation was cleared and two became fuzzy. Use the reported line numbers to
identify each entry. For example, `(base):9 (head):10`
locates the message at line 9 in the merge base catalog and line 10
in the final catalog. Form indices start at zero.

| Finding | Action | Exit when alone |
| --- | --- | --- |
| `translation.lost` | Restore cleared text, including each listed plural form. Marking the entry fuzzy does not hide a loss. | 1 |
| `translation.new-fuzzy` | Review the retained translation before clearing the fuzzy flag. | 0 |
| `translation.now-source` | Confirm the original wording is intentional. Common technical terms such as Git and HEAD are exempt. | 0 |
| `review_required` | Check the plural rule and the new forms. The checker can still detect an entire translation being cleared. | 1 |

Every active template message contributes to the first matching state
in the order missing, fuzzy, empty, partial, complete. Only an empty
string counts as empty. Unknown evidence is reported separately and
makes the full matrix unavailable. With complete evidence the `-vv`
matrix uses that state order for `(base)` rows and `(head)` columns.

Missing includes a changed plural declaration, also shown as rewritten.
Extra counts active PO messages outside the template. A changed context
or msgid can appear as a removal and an addition. Neither is a lost
translation. The static POT check still handles missing and extra entries.

The changes line compares the complete translations in the two PO files
directly, including messages outside the current POT.

- `added` counts messages complete only at the head, including new
  messages and translations completed from empty, partial or fuzzy.
- `removed` counts messages complete only at the base. This includes
  upstream deletions and translations that became incomplete.
- `modified` counts complete translations whose decoded text changed.
  A plural message counts once even if several forms changed.
- `unchanged` appears with `-v` and counts identical complete translations.

A changed context, msgid or plural source creates a different identity.
If both translations are complete, count one removal and one addition.
Unknown states do not establish additions or removals. Incomparable
plural forms are excluded from modified and unchanged counts.

The regressions line appears only when there are findings. Each message
contributes to one category. A change back to source can count as both
`modified` and `now-source`. Removing a message dropped upstream counts
as `removed` without triggering `lost`.

An unreadable Git object causes exit 2. Unusable historical content can
leave only current coverage. Turning off Go format checks does not turn
off translation comparisons. Generic policy, filtered ranges and
`--pot-file=no` skip them.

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

## Git PO headers

The **PO header** section groups header diagnostics before syntax and
translation format results. The source labels identify Git policy, Go
checks and `msgfmt`. Matching findings appear once at the highest severity.
An unrelated fatal error does not turn a `msgfmt` warning into an error.
Use `-v` to see sources and details on separate lines.

For example, running `git po-helper check-po --pot-file=no po/fr.po`
with `Language: de` on line 8 exits 1 and reports

```text
❌ PO header
    ERROR   [po/fr.po:8]  header.locale-mismatch expected Language "fr", got "de" [Git]
```

Check the intended language before fixing either the filename or the
declaration. The filename must be a valid locale. Case and separators
in the declaration can vary (`pt-PT` matches `pt_PT.po`). A different or
missing region or script fails. A valid extension on a matching locale,
such as `fr.UTF-8`, prompts review. It cannot hide a different locale.

Git requires one active header. The first word of `Project-Id-Version`
must be Git (case insensitive). Declare `Language`,
`Content-Type: text/plain; charset=UTF-8` and
`Content-Transfer-Encoding: 8bit` once each. Duplicates of these fields,
the project or `Plural-Forms` fail even when values agree. A quoted
`Charset = "utf-8"` is valid, a second charset is an error. Native
`msgfmt` may still object. A merged report preserves its failure status.

The entire file must be UTF-8, including comments and obsolete lines.
After joining continuation lines and decoding PO escapes, each active
`msgstr` (including fuzzy entries and the header) must also be UTF-8.
For example, `\303\251` encodes é and may span continuations. A lone
`\351` fails. Each plural index must decode independently.

| Input or option | Git header checks |
| --- | --- |
| Default `check-po` | Supplied PO files and immediate PO children of directories |
| Default `check-commits` | Direct `po/*.po` additions and content changes, including inherited final versions and renamed targets |
| Nested files in commits, deletions, mode or attribute changes alone | No new header checks. Existing path, mode, syntax and filter rules still apply where relevant |
| Direct POT argument or changed direct `po/*.pot` in commits | Git project and CamelCase config names only. Translation fields and locale filenames are unnecessary |
| `--pot-file=no` | Keeps independent checks, including standalone POT. Unavailable with strict `check-po --policy=git-l10n` |
| `--no-go-format-check` | Keeps native, Git header and encoding checks. Skips plural advice |
| Explicit `--policy=generic` or the separate `update` command | Previous per-project behavior, including existing POT support |

Every checked revision must pass, even if the problem predates the
change. Editing only the body exposes an old mismatch. Repairing it
later leaves the earlier violation in the range. Inspect the revision
in the report. A repeated path at the same revision is checked once.

Standalone templates need readable config definitions in
`Documentation/config` (`.txt` or `.adoc`) relative to the project
containing the POT or in the same commit tree. Missing definitions
give exit 2 even when a project error is also reported. A comparison
template supplied via `--pot-file` has separate validation.

### Advice that leaves the exit status unchanged

- Use a numeric zone for `PO-Revision-Date`, e.g. `2026-01-01 12:00+0000`.
  Placeholders, invalid dates and times more than 24 hours ahead warn.
  Old dates are valid.
- Only exact template values trigger contact advice for `Last-Translator`
  and `Language-Team`. Team names, URLs, lists and proxy submissions are fine.
- For trusted final comparisons (strict `check-po` and default PR checks),
  `-v` shows different `POT-Creation-Date` instants in UTC. Missing,
  ambiguous or invalid dates skip this comparison. Message coverage
  uses the same template snapshot.
- Git's `zh_TW` catalog normally uses one plural form. Multiple observed
  results for active translations in reliable samples from 0 to 1000
  prompt review. Sampling cannot establish equivalence. The two forms
  in `zh_CN` are valid. Invalid expressions and indexes still fail.

See the [frozen catalog results](po-header-compatibility.md) for
historical exceptions and offline reproduction.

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
