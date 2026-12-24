# Reading check-commits and check-po reports

Read the first line of each finding for the severity and location.
Both commands default to `--format=text`. To save Markdown, redirect
stdout for either command.

```sh
git po-helper check-po --format=markdown --pot-file=no po/ >report.md
git po-helper check-commits --format=markdown main..HEAD >history.md
```

Both commands write warnings, violations, statistics and the result to
stdout. Usage and execution errors go to stderr. An incomplete report
still summarizes the affected files on stdout. `check-commits` also
offers a separate Markdown preview. Only terminal text uses ANSI styling.

## Checking files directly

Start at the final `Result` line, then use `Failures` to find the files
to revisit. The first applicable row determines the outcome.

| Result | Exit | Meaning |
| --- | ---: | --- |
| INCOMPLETE | 2 | An execution error prevented a check. Correct the cause and rerun. |
| FAILED | 1 | At least one check found a violation. |
| PASSED WITH WARNINGS | 0 | Review the warnings. No violation blocked the check. |
| PASSED | 0 | No warnings or violations. Informational messages are possible. |

An invalid format is a usage error (2) before any checks run.
Use `-q` to omit statistics, summary and result, or `-qq` to hide
ordinary warnings too. [Visibility](#visibility-and-exit-status) does
not change the exit status.

Multiple files share numbered sections. Empty sections disappear.
A single file needs no numbering or repeated path heading. A clean
single PO can show just the translation table and final result.

- **File checks** groups findings by input path. An identical pattern
  fix appears once per rule within a file. Use `-v` to see each fix
  and individual successful `msgfmt` results.
- **Translation statistics** counts active PO entries, excluding the
  header and obsolete entries. A fuzzy entry counts as Fuzzy first.
  Otherwise any nonempty form counts as Translated, even if identical
  to the source or part of an incomplete plural. An entirely empty
  entry counts as Untranslated. Each entry contributes once to its row
  and to the multi-file total. Standalone POT files have no translation row.
- **Summary** counts each checked file once, including standalone POT
  files. Warnings alone count as a pass. A file with both violations
  and an execution error counts as incomplete and retains both reasons.
  A shared template failure counts once for the invocation. The affected
  files still show which checks could not finish.

The Syntax row counts syntax checks. A syntax pass alone cannot establish
that a file passed. Errors and warnings count primary diagnostics at their
effective severity. One mismatch listing two variables counts once.
Excerpts, continuation lines and advice add nothing. Execution errors
have a separate count.

With a comparison template, Missing counts template entries absent
from the PO and Extra counts PO entries outside the template.
`--pot-file=no` omits those columns. A `?` means a value is unknown,
including a total with an unknown contribution. A dash means the count
does not apply.

`--core` adds a separate **Core translations** table. It matches
`git-core.pot` against the original PO before `msgmerge` updates a
temporary copy. Translated, Fuzzy, Untranslated and Missing add up to
Core total. Entries outside core are ignored, so there is no Extra
column. Core checks do not add a second file to the summary.

Pattern labels such as `[po/fr.po:9]` and `[fr.po@abc1234:9]` locate
the one-based start of the `msgid` in the working file or the named
revision. A plural diagnostic identifies the zero-based form, including
`msgstr[0]`, when known. Other checks may point to a specific field.
For `[po/fr.po:9] (core)`, open line 9 of the original PO. A label like
`[po/fr.po] (core)` means the checker could not reliably map a location
back to that file, for instance after a fuzzy rewrite.

Translation, entry order and obsolete entry reports show up to three
examples per finding. Use `-v` to show all of them. Open the indicated
`msgid` or `#~ msgid` line in the PO. For a missing translation entry,
open the template instead. A label such as `[po/git.pot:125]` names a
local template. `[POT:125]` refers to a downloaded or generated template.
If the original line is unknown, the label omits the number.

For missing header fields, the number points to the header's `msgstr`.
A literal `\\n` in header metadata points to the physical line containing
the escape. For location comments, `[po/fr.po@index:8]` identifies the
`#:` line in the staged file. Inspect it with `git show :po/fr.po`.
When a comment is missing, the example points to the entry's `msgid`.

**Plural mismatch** groups differences in `msgid_plural` into one error
per file. Each entry points to the PO's `msgid` line. **Expected** shows
the POT declaration and **Found** shows the PO declaration. A declaration
is missing if only the POT has it, unexpected if only the PO has it, and
changed if both have it with different text. Even identical singular and
plural source strings require plural forms when the POT declares them.

**Entry order mismatch** counts the fewest individual entries that need
to move to restore the template order. Only entries shared by the PO and
POT participate. For example, if the template lists A, B, C, D and the PO
lists D, A, B, C, moving D to the end fixes the order in one move. When
several solutions are equally short, examples come from one such solution.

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

The default text report uses numbered headings and space-aligned
tables. Empty sections are omitted. For `check-commits`, stdout
contains the report, including check warnings and violations. stderr
carries argument errors and execution failures. For example, an
invalid translation appears in the report, while a missing `msgfmt`
is reported on stderr.
Only a terminal receives ANSI styling. To save a full report with
level-three Markdown headings and pipe tables, run
`git-po-helper check-commits --format=markdown BASE..HEAD >report.md`.
Use `--markdown-preview=preview.md` for a separate, bounded
[Markdown preview](../README.md#choosing-a-check-commits-report-format)
in either format.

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
    ERROR   [po/zh_CN.po:9]  mismatched patterns: --verbos, --verbose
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

For offline comparisons of historical and current text reports, see
[replay formats and plural attribution](../test/typo-eval/cases.md#replaying-text-reports).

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
- For trusted final comparisons (Git `check-po` with a fixed POT path and default PR checks),
  `-v` shows different `POT-Creation-Date` instants in UTC. Missing,
  ambiguous or invalid dates skip this comparison. Message coverage
  uses the same template snapshot.
- Git's `zh_TW` catalog normally uses one plural form. Multiple observed
  results for active translations in reliable samples from 0 to 1000
  prompt review. Sampling cannot establish equivalence. The two forms
  in `zh_CN` are valid. Invalid expressions and indexes still fail.

See the [frozen catalog results](po-header-compatibility.md) for
historical exceptions and offline reproduction.

## Unicode and terminal controls

By default, `check-po` and `check-commits` inspect the header and each
active translation, including fuzzy and plural forms. Git rules apply
even if `Project-Id-Version` is missing or names another project.
`--policy=generic` skips these Unicode checks. The checker reads
decoded PO strings without changing the file.

```text
WARNING [po/ga.po:18198]  2 consecutive zero-width spaces after an ordinary space (U+200B).
                          Translation: tá cosc <U+200B><U+200B>ar líne nua in …
                          Location: msgstr, characters 9–10
                          Fix: Remove both zero-width spaces and keep the ordinary space.
```

The excerpt shows decoded text around the first affected character.
Control characters appear as `<U+XXXX>`. A literal `<` appears as `\<`
and a literal backslash as `\\`. Ellipses mark omitted text. File-level
findings such as an initial BOM have no translation excerpt.
Physical lines start at one and include PO continuation lines. Character
positions count Unicode code points from one within each decoded field,
including individual plural forms such as `msgstr[1]`.

Use `-v` to see the rule, source, comparison evidence when available,
and zero-based byte offset in the original file. A numeric escape points
to its backslash. For example, the first U+200B above starts at byte
offset 563879. The POT snapshot SHA-256 is also shown only with `-v`.

- `unicode.control` rejects NUL, ESC, CR, DEL and other C0/C1 controls
  except TAB and LF. A BOM or unusual spacing produces a warning.
- `unicode.bidi-unbalanced` identifies unmatched directional controls.
  Each paragraph and plural form has its own scope. Nesting above 125
  requires review.
- `unicode.invisible-added` flags unexpected invisible characters.
  A new directional override or a change to the text it encloses requires
  review. Check the indicated range against the source and the previous
  translation. Preserve intentional layout when correcting a translation.

Consecutive U+200B zero-width spaces produce one diagnostic with a
character range and count. After an ordinary space, keep that space and
remove the redundant U+200B characters. A single break between Thai
characters in Thai or Khmer characters in Khmer is allowed. A break
inside a recognized Git command word, option or configuration key is an
error because copying the text can change the command. A dotted name
in prose needs both a matching source token and a documented Git key.
Explicit `git config` and `git -c` assignments can also use custom keys.
For example, `https://example.<U+200B>org/` warrants a warning, while
`git config example.<U+200B>org true` fails the check. The checker
leaves the PO file untouched.

Control errors in earlier revisions still fail a PR after a later fix.
The final comparison uses the merge base where a matching message and
form are available. Standalone checks and ranges without a comparable
baseline report static evidence only. `Review required` findings exit with 1,
as do confirmed errors. Warnings alone leave the exit status at 0.

### Reviewing Unicode exceptions

Inspect the original PO bytes and the decoded text around each reported
position. A control in the source does not grant permission to insert
additional occurrences. Keep any reviewed exception in the checker’s
`unicodeExceptions` table with its locale, exact message identity,
translation field, code point, character position and a written reason.
Include a regression test for a nearby occurrence outside the exception.
The checked repository cannot supply its own exceptions. NUL and
unbalanced directional controls cannot be exempted.

### Offline Unicode replay

The initial replay used all 23 PO files and `po/.gitattributes` from the
[frozen master catalog set](po-header-compatibility.md) at
`be38539fbd77a80afb21fa2096ac8d85c762a077`. The local Git POT had SHA-256
`420bb1b0276723a175c1d66e2995d1948f78965133ee9976a5cca91c7efd75a9`.
The baseline was `11f7ed418f20ada183ea54624f233f092afd1290`. Both builds
used Go 1.27.4 and GNU gettext 1.0. Run each binary from the same
isolated Git repository with the PO files and attributes in the index.

```sh
git-po-helper check-po --policy=git-l10n --pot-file=po/git.pot po/*.po
git-po-helper check-po --policy=generic --pot-file=no po/*.po
```

Both commands returned 1 on both builds due to existing findings.
Generic output matched byte for byte. The only additions in strict mode
were six U+200B warnings in `po/ga.po`. Lines 18198, 22725 and 24886
each contained two consecutive zero-width spaces following a normal
space. The grouped diagnostics report these same six characters as
three warnings at positions 9–10, 220–221 and 12–13 respectively.
No exceptions were added. This replay measures static findings.
`test/t0048-unicode-controls.sh` exercises history and merge comparisons.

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
