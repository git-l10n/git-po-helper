# Integrated default rule evaluation

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Compared the pinned checker `dcf8e7aa87f75b22179fce333bdfb1b16a979a79`
with the untagged build of `eece854cf266aa29f7300488e42c093b6f0da3d6`.
The frozen catalog revision is `417d49fce2fe06cbe57d5e81f450873548de69aa`.
The local `po/git.pot`, `bg.po`, `fr.po` and `zh_CN.po` reference inputs
passed the pinned SHA-256 checks.

## Labeled fields

The [per-case ledger](combined.tsv) gives the family, locale, target field,
expected error and both outcomes for every ID. Each family's adjacent
`.cases.json` contains the entry key, mutation when applicable, matching
diagnostics and rationale. The replay retains the isolated entry, PO
and raw logs for each ID. Each row counts once per checker.

| Input | Checker | TP | FP | FN | TN | Scored | Pending |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original translations | Baseline | 2 | 0 | 31 | 99 | 132 | 3 |
| Original translations | Default | 21 | 0 | 12 | 99 | 132 | 3 |
| Controlled edits | Baseline | 27 | 0 | 63 | 3 | 93 | 3 |
| Controlled edits | Default | 66 | 0 | 24 | 3 | 93 | 3 |

On the 225 jointly attributable fields, 19 original errors and 39
injected errors changed from FN to TP. There were zero FP→TN, TP→FN or
TN→FP transitions. Three controlled edits exercise equivalent shell
braces. The three pending original cases are Bulgarian descriptions that
retain the function name and omit call parentheses. On the three pending
edits, the legacy warning names `refs/heads/` and cannot establish
whether the checker detected the missing refspec colon. These six cases
are outside both denominators. Two historical Portuguese false positives
fixed by the variable rule are documented in its family report, outside
the frozen sample.

| Reference file | FN→TP | TP→TP | FN→FN | TN→TN | Pending |
| --- | ---: | ---: | ---: | ---: | ---: |
| bg.po | 13 | 9 | 11 | 33 | 1 |
| fr.po | 13 | 9 | 8 | 33 | 1 |
| zh_CN.po | 13 | 9 | 8 | 33 | 1 |

## Full catalogs

The whole-file replay compares emitted diagnostics and exit status.
Completeness, obsolete entries, and msgfmt output matched across versions.
All 25 exit codes matched. Both Bulgarian files exited 0 and all other
inputs exited 255. See the [per-file coverage and exit codes](inline-config.md#unlabeled-catalog-comparison)
for the missing, fuzzy, untranslated, obsolete and extra entry counts.

| Catalogs | Added pattern diagnostics | Adjudication |
| --- | ---: | --- |
| Fixed ca | 1 | Root pathspec changed to `:/n`. |
| Fixed ga | 14 | Eight rebase actions, two configuration values, two Git filenames, one transport scheme and one pathspec keyword. |
| Fixed pt_PT | 2 | Reversed boolean value and incorrect rebase alias. |
| Fixed tr, zh_TW | 1 each | Missing root pathspec and missing magic keyword, respectively. |
| Fixed af, bg, de, el, es, fr, id, is, it, ko, pl, pt_BR, ru, sv, uk, vi, zh_CN | 0 | Pattern output identical. |
| Reference bg, fr, zh_CN | 0 | Pattern output identical. |

All 19 additions were attributed to confirmed fields in isolated originals.
Eleven existing pattern diagnostics remained, with zero removed, changed
or unresolved diagnostics in this whole-file comparison. Unannotated
entries supply no denominator for a false-negative rate.

## Rule decisions

| Default | Offline | Reason for holding the offline family |
| --- | --- | --- |
| [Inline configuration](inline-config.md) | [Dynamic configuration keys](dynamic-config.md) | Repeated examples have overlapping legacy diagnostics. |
| [Configuration commands](config-command.md) | [Command paths and actions](command-path.md) | Nine historical findings have unresolved overlaps. |
| [Long option values](long-option.md) | [Short options and separators](short-option.md) | A historical Swedish warning has unresolved ownership. |
| [Pathspecs](pathspec.md) | [Refs and revision expressions](revision.md) | Four remote-ref examples have overlapping evidence. |
| [Fixed paths](fixed-path.md) | [Refspecs](refspec.md) | Three legacy warnings do not identify the missing colon. |
| [Transport schemes](transport.md) | [Format atoms](format-atom.md) | Two Bulgarian mutations have overlapping diagnostics. |
| [Rebase instructions](rebase.md) | [Function calls](function.md) | Three descriptions use a quoted name for a call. |
| [Shell and environment variables](variable.md) | | |

## Reproduce

From the helper repository set `git_po` to the localization checkout,
`reference_po` to the directory holding the four reference files, and
`work` to an empty absolute directory. The final version includes all
eight promoted families without build tags.

```sh
baseline=dcf8e7aa87f75b22179fce333bdfb1b16a979a79
current=eece854cf266aa29f7300488e42c093b6f0da3d6
git worktree add --detach "$work/baseline-src" "$baseline"
git worktree add --detach "$work/current-src" "$current"
(cd "$work/baseline-src" && go build -o "$work/baseline" .)
(cd "$work/current-src" && go build -o "$work/default" .)
python3 -B test/typo-eval/freeze.py "$git_po" "$reference_po" "$work/snapshot"
jq -s add test/typo-eval/reviews/*.cases.json >"$work/cases.json"
python3 -B test/typo-eval/replay.py "$work/snapshot" "$work/results" \
  --baseline "$work/baseline" --candidate "$work/default" \
  --candidate-revision "$current" --cases "$work/cases.json"
python3 -B test/typo-eval/check_attribution.py "$work/baseline" "$work/default" \
  "$work/snapshot/reference/po/fr.po"
go test ./util -run 'TestRepeated(MultibyteField|FieldWithActiveRules)'
make test
```

`results/report.json` contains the per-version counts by locale, input
kind and rule, timings, binary hashes and log sections. Catalog checks
totaled 14.03 s for baseline and 17.70 s for default on darwin/amd64,
Go 1.27.4, Git 2.56.1.743.g86e79b2795 and msgfmt 1.0. These sums exclude
isolated replay and are one observation on this host. The real-checker
attribution tests cover reordered same-text contexts, a separate option
warning alongside a missed configuration value, an ambiguous plural,
and duplicate fields after a multibyte transformation. The integration
suite exercises a changed `checkout.defaultRemote=origin` in both
`check-po` and `check-commits`. Both succeed silently for this check in
`none`, warn and succeed in `warn`, and diagnose the field and fail in
`error`.
