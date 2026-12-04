# Active translation catalogs at Git v2.56.0

Checker revision `fbbc533`, default build. The inputs were the 12 requested
PO files from Git `v2.56.0` and its generated `po/git.pot`, as described in
the [corpus baseline](remaining-results.md#corpus-baseline). The
[field ledger](active-catalogs-v2.56.0.tsv) gives an exact source key and
one missed field for each of 37 distinct release entries. Each is an active,
non-fuzzy translation of a template entry. Checking the isolated original
with typo reporting in error mode returned 0 in every case.

| PO | Full exit | Entries with literal warnings | Literal diagnostics | Verified missed entries |
| --- | ---: | ---: | ---: | ---: |
| af | 0 | 0 | 0 | 0 |
| bg | 255 | 3 | 3 | 3 |
| ca | 255 | 1 | 1 | 1 |
| fr | 255 | 0 | 0 | 3 |
| ga | 255 | 15 | 22 | 19 |
| id | 255 | 6 | 7 | 5 |
| pt_BR | 255 | 0 | 0 | 0 |
| sv | 255 | 2 | 2 | 2 |
| tr | 255 | 3 | 3 | 0 |
| uk | 255 | 4 | 4 | 3 |
| zh_CN | 255 | 0 | 0 | 1 |
| zh_TW | 255 | 1 | 1 | 0 |
| Total | | 35 | 43 | 37 |

Full-file failures include obsolete entries, template completeness and entry
order. French, Brazilian Portuguese and Simplified Chinese failed the
obsolete-entry check with zero literal diagnostics. Reviewing the reported
source/translation pairs found no confirmed false alarm in the 43 diagnostics.
The Indonesian branch synopsis moves a closing bracket past both deletion
flags, producing two field diagnostics for one misplaced bracket.
The Irish rebase help contains eight changed action words in one entry.

The search for silent errors compared actual source and translation fields
in command synopses, alternatives, long options, fixed paths, ref names
and embedded command examples. Candidates were reviewed in context. Multiple
errors in one entry contribute one row. Zero in the last column means this
search did not confirm a miss. It does not establish a corpus-wide error rate.

## Regression cases worth adding

| Family | Release error to catch | Control to preserve |
| --- | --- | --- |
| Optional long options | Indonesian `git reflog drop` uses `--single-worktee`; Bulgarian `git init` omits `--ref-format`; Catalan and Indonesian `git fsck` omit `--[no-]references`. | Permit translated option operands and whitespace between synopsis groups. Parse nested brackets and optional negation before comparing fixed names. The legacy normalization for bracketed text can hide these fields. |
| Alternatives | French substitutes `good\|bad` for both bisect alternatives; Ukrainian translates the builtin terms. Irish translates both values of `--update-refs=(branches\|head)`. | Translate the user-defined placeholder in `bad\|new\|<term-new>`. Keep each fixed alternative associated with its own command form. |
| Command actions and token boundaries | French `git refs exist`; Swedish `git bisect reset` for `git bisect start`; Simplified Chinese splits `check-rules` across a newline in the translated string. | Translate prose after a command, e.g. the French verb following `git write-tree` in “git write-tree failed to write a tree”. Distinguish a newline in the decoded string from PO source-line wrapping. |
| Fixed path and ref components | Irish translates `.git/shallow` and lowercases `%s/HEAD` in five distinct messages. | Allow a descriptive translation of “remote HEAD” in prose. Match the fixed component inside the quoted reference. |
| Raw spelling before locale normalization | Swedish `--dirstat=filer` passes because the Swedish dictionary rewrites it to `--dirstat=files`. Ukrainian uses an em dash for the long option `--verbose`. | Localize a metavar following a fixed option value. Check the raw option spelling inside the example. |
| Sentence punctuation | Adding a sentence-final ASCII period to the otherwise intact French or Afrikaans translation of `--fixed-value only applies with --value=<pattern>` changes the isolated exit from 0 to 255. Both report a mismatch between `--value=<...>` and `--value=<...>.`. | Keep a period inside a quoted literal or between components of an argument significant. These two valid translations were constructed from release entries and are outside the release ledger. |

The Swedish `git describe --tag` for `--tags` was left outside the confirmed
count because a shortened option may be accepted as an abbreviation.
The Catalan `git config advice.ignoredHook false` also warrants separate
treatment because the legacy command syntax can set the same value as
`git config set advice.ignoredHook false`.

## Reproduction

Set `checker` to the absolute path of the binary built from the recorded
revision. From the Git v2.56.0 checkout, run the full check on each file.
The following example also isolates the otherwise silent French action typo.

```sh
for lang in af bg ca fr ga id pt_BR sv tr uk zh_CN zh_TW
do
    LC_ALL=C "$checker" check-po --pot-file="$PWD/po/git.pot" \
        --report-typos=error "po/$lang.po"
done

work=$(mktemp -d)
msggrep --msgid --fixed-strings -e 'git refs exists <ref>' po/fr.po -o "$work/fr.po"
LC_ALL=C "$checker" check-po --pot-file=no --no-check-filter \
    --report-typos=error "$work/fr.po"
```

For multiline ledger keys, match the `msgid` string returned by
`msg-select --json`. Retain the original header, flags and translation forms
when serializing the isolated entry.

## Remediation plan

1. Isolate the 37 release entries and require a diagnostic for the nominated
   field in each. Add valid French and Afrikaans sentences with terminal
   punctuation and negative controls for quoted values and command arguments.
2. Compare bracketed long option names, option/operand boundaries and
   fixed alternatives in identifiable command synopses. Preserve localized
   metavariables, equivalent reordering and negated option syntax.
3. Check the selected subcommand, fixed path and symbolic-ref leaf in
   context. Remove the Swedish substitution that masks a fixed value.
4. Replay the 12 catalogs and the existing 229 labels against the prior
   checker, inspect added and removed diagnostics, and run the full suite.

## Verification after remediation

All 37 isolated release translations now report the field identified in
the ledger. Both valid sentence-final punctuation controls pass. Across
the 12 full catalogs, entries with literal diagnostics increased from 35
to 74, and individual diagnostics increased from 43 to 107. The two
additional entries are a missing `[-e]` in Catalan `git notes add` usage
and an extra hyphen in Indonesian `git refs verify [---verbose]` usage.
Both have regression tests. Review of the new diagnostics found no
confirmed false positive in these catalogs.

The separate 229-label replay preserved every target diagnostic and
classification (122 true positives, 101 true negatives, six pending).
All 25 replay catalogs retained their previous exit codes. Run
`go test ./util -run 'TestActive(CatalogControls|ReleaseFields)' -count=1`
for the active-catalog regression tests, or `make test` for the full suite.
