# Shell expansions and environment names

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable field comparisons for simple shell expansions and documented Git
environment names. A standalone `$name` may become `${name}`. Dropping
braces from `${name}suffix` changes the expanded name. Directory slots
such as `<GIT_DIR>/info/grafts` allow localized metavar names.

## Isolated field results

| [Labeled fields](variable.cases.json) in bg, fr and zh_CN | Pinned baseline | Previous default | Candidate |
| --- | --- | --- | --- |
| Original shell expansions and environment names | 6 TN | 6 TN | 6 TN |
| Add braces around the intact standalone shell name | 3 TN | 3 TN | 3 TN |
| Shorten `$HOME` or `GIT_AUTHOR_NAME` | 6 TP | 6 TP | 6 TP |

All 15 fields were attributable. The six existing true positives now
identify the expected and observed names in a single field diagnostic.
No labeled field was a false positive, false negative or pending.

## Full catalog comparison

| Input | Locales | Candidate versus previous default |
| --- | --- | --- |
| Fixed | af, bg, ca, de, el, es, fr, ga, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical diagnostic sections and exit codes for all 22. |
| Reference | bg, fr, zh_CN | Identical diagnostic sections and exit codes for all three. |

Earlier enabled rules account for differences from the pinned baseline
in ca, ga, pt_PT, tr and zh_TW. See the
[template coverage inventory](inline-config.md#unlabeled-catalog-comparison).

The historical Portuguese `po-2.31.1` integration catalog exposed two
legacy false positives outside the frozen denominator. Its commit-message
headings translate `#${n}` as `nº${n}` and preserve the expansion in both
cases. Comparing the exact expansion removes both warnings. The integration
expectation retains all other diagnostics.

## Reproduction

Prepare the [snapshot and pinned baseline](inline-config.md#reproduction).

```sh
candidate=feb08d5b0b2994be7468e82fb63255b8cdf0eda4
git worktree add --detach "$work/variable-src" "$candidate"
(cd "$work/variable-src" && go build -o "$work/default" . &&
 go build -tags typo_variable -o "$work/variable" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/variable-results" \
  --baseline "$work/baseline" --candidate "$work/default" \
  --candidate-revision "$candidate" --family variable "$work/variable" \
  --cases test/typo-eval/reviews/variable.cases.json
```

On darwin/amd64 with Go 1.27.4, Git 2.56.1.743.g86e79b2795 and msgfmt
1.0, the catalog checks took 10.95 s for the pinned baseline, 12.76 s
for the previous default and 12.90 s for the candidate. The promoted
default took 16.65 s and reproduced all candidate diagnostic sections,
exit codes and isolated field results.
