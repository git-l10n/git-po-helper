# Short options and the argument separator

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The default checker compares short options and the argument separator in
paired Git commands. The qualification runs below used the historical
`typo_short_option` build tag.

## Labeled fields

The [annotations](short-option.cases.json) identify a single field in each
case. Each reference locale contributes two originals and their mutants.
One mutant substitutes `-z` for `-e` in the `git cat-file` alternatives.
The other makes the optional `[--]` separator mandatory in `git add`.

| Input | Locale | Fields | Pinned baseline | Previous default | Candidate |
| --- | --- | ---: | --- | --- | --- |
| Reference originals | bg, fr, zh_CN | 6 | 6 TN | 6 TN | 6 TN |
| Injected errors | bg, fr, zh_CN | 6 | 6 FN | 6 FN | 6 TP |
| Tracked originals | ga, id, uk | 6 | 6 FN | 6 FN | 6 TP |

All remaining matrix cells were zero. The six tracked fields come from
five messages. In the Indonesian `git branch` example the misplaced closing
bracket affects both `-d` and `-D`. Each annotation names the other field's
diagnostic so either omission would count as a miss.

## Full catalog differences

| Input | Locale | New findings over the previous default | Adjudication |
| --- | --- | ---: | --- |
| Tracked | ga | 1 | In `git checkout`, `--<comhad>` joins the separator to the file argument. |
| Tracked | id | 4 | `git branch` makes both deletion options optional. `git reset` joins the separator to its path. `git submodule summary` makes its separator mandatory. |
| Tracked | uk | 1 | `git checkout-index` uses an em dash in place of two hyphens. |
| Tracked | af, bg, ca, de, el, es, fr, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, vi, zh_CN, zh_TW | 0 | The complete pattern sections matched. |
| Reference | bg, fr, zh_CN | 0 | The complete pattern sections matched. |

The candidate removed or changed zero existing diagnostics. Other sections
and exit codes matched the previous default in all 25 runs. The preceding
default already included the three findings from the [config command
review](config-command.md). Coverage is reported separately in the
[frozen catalog inventory](inline-config.md#unlabeled-catalog-comparison).
The 25 checks took 10.73 s for the baseline, 11.61 s for the previous
default and 13.38 s for the corrected candidate, using Go 1.27.4
(darwin/amd64), Git 2.56.1.743.g86e79b2795 and msgfmt 1.0.

The initial run on `ef883c1` incorrectly reported missing separators in
three Bulgarian synopses whose continuation began with a localized
metavariable. The corrected candidate accepts those `git bisect start`,
`git hook run`, and `git last-modified` lines. They are regression tests.

## Historical fixtures

The tagged checker detected a missing hyphen in the Swedish
`git stash` usage, where `[-S|--staged]` became `[S|--staged]`.
The separate `po-2.31.1` Swedish fixture added an overlap warning for the
legacy `--format=<...>...` finding in `git verify-tag [-v | --verbose]`.
Its exact legacy span could not be attributed to the short flag. This
overlap kept the initial candidate offline. The two historical results are
outside the frozen field counts.

## Candidate replay after command-path enablement

On top of `68cfbe3`, the candidate pairs identical short options without
claiming their bytes. Replaying the Swedish `po-2.31.1` catalog now gives
byte-identical default and candidate output, including the malformed
`--format` warning. On the historical master fixture the only additional
finding is the missing hyphen in `-S`.

The independent zh_TW controls use an unquoted `Run git cat-file -e`
example. The candidate accepts the original (exit 0) and identifies the
substitution `-e` → `-z` (exit 255). For this inline form, only a known
command followed exclusively by standalone flags up to the line end
provides a boundary for comparison.

The 18 labeled fields reproduced the table above (12 TP, 6 TN).
The six diagnostics in ga, id, and uk from the table also appeared
in this replay. The final whole-file review identified two more in id
after the checker started following wrapped usage lines. The Indonesian
`git cat-file` synopsis changes `[-Z]` to `[-z]`, a confirmed error.
The `git hook run` synopsis retains the separator in
`<nama kait> [-- <argumen kait>]`, a false alarm. Other sections and
exit codes matched in every run.

## Default enablement

On all 25 catalogs, the untagged build reproduced the reviewed candidate's
complete output and exit codes. Its 12 previously missed fields are listed
below by annotation ID. Each now produces the expected field diagnostic.
All six reference originals remained TN.

| Fields | IDs |
| --- | --- |
| Substituted short flag | `bg-flag-mutant`, `fr-flag-mutant`, `zh_CN-flag-mutant` |
| Changed optional separator | `bg-separator-mutant`, `fr-separator-mutant`, `zh_CN-separator-mutant`, `id-optional-separator` |
| Malformed separator | `ga-separator`, `id-separator`, `uk-separator` |
| Changed deletion flag optionality | `id-delete`, `id-force-delete` |

The untagged zh_TW CLI accepts `Run git cat-file -e` (exit 0) and reports
the `-z` substitution (exit 255). Both historical Swedish integration
tests pass with the new default: the master fixture adds the missing
`-S` finding, and the older fixture retains its independent malformed
`--format` diagnostic.

The follow-up recognizes a multiword angle-bracket metavar before grouped
arguments on a continuation line. In the Indonesian example the checker
accepts the intact separator and detects its deletion. Across all 25
catalogs the only change from `5dde465` is the removal of that false
alarm. The separate `[-Z]` diagnosis remains. All 18 annotated fields
retain their outcomes.

## Reproduction

Prepare the frozen snapshot and pinned baseline binary with the
[replay instructions](inline-config.md#reproduction). For the replay after command-path
enablement, select the commit that introduced the Swedish ownership
regression test. To reproduce the initial evaluation instead, set
`candidate=c1c48e3685f38113b97b3655e68f5c07df91ef81` before creating the
worktree. Use a fresh work directory for each run.

```sh
candidate=$(git log --reverse --format=%H -S'func TestShortOptionKeepsSwedishFormatWarning(' -- util/check-po-short-option_test.go | head -1)
git worktree add --detach "$work/short-src" "$candidate"
(cd "$work/short-src" && go build -o "$work/short-default" . &&
 go build -tags typo_short_option -o "$work/short-candidate" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/short-results" \
  --baseline "$work/baseline" --candidate "$work/short-default" \
  --candidate-revision "$candidate" --family short_option "$work/short-candidate" \
  --cases test/typo-eval/reviews/short-option.cases.json
(cd "$work/short-src" && go build -tags typo_short_option -o git-po-helper . &&
 cd test && sh t0036-typos-in-sv.sh -v)
```

For default enablement, reuse the pinned baseline, snapshot and tagged
candidate from the post-command-path replay above:

```sh
promoted=$(git log -1 --format=%H --diff-filter=D -- util/check-po-short-option-candidate.go)
git worktree add --detach "$work/promotion-src" "$promoted"
(cd "$work/promotion-src" && go build -o "$work/promoted" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/promotion-results" \
  --baseline "$work/baseline" --candidate "$work/promoted" \
  --candidate-revision "$promoted" --family short_option "$work/short-candidate" \
  --cases test/typo-eval/reviews/short-option.cases.json
diff -r "$work/promotion-results/candidate" "$work/promotion-results/short_option"
python3 test/typo-eval/remaining.py "$work/promoted" "$work/snapshot" \
  "$work/promotion-controls" >"$work/promotion-fields.tsv"
(cd "$work/promotion-src" && make test)
```
