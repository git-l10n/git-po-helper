# Short options and the argument separator

Keep the rule available through the `typo_short_option` build tag. A
historical Swedish fixture produced an unresolved overlap when testing the
candidate through the normal checker.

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
pending finding keeps the rule offline. The two historical results are
outside the frozen field counts.

## Reproduction

Prepare the frozen snapshot and pinned baseline binary with the
[replay instructions](inline-config.md#reproduction). Build the corrected
candidate at the commit that first contains this report.

```sh
candidate=$(git log -1 --diff-filter=A --format=%H -- test/typo-eval/reviews/short-option.md)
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
