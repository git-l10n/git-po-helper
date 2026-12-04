# Inline configuration assignment review

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable the inline assignment value rule. Six injected value substitutions became
detectable. All six original translations preserved the field. The three builds
produced identical pattern sections, other diagnostics and exit codes on each
of the 25 unmodified catalogs.
The promoted default build reproduced the tagged build's exit codes,
diagnostics and all 12 isolated field outcomes in a second replay.

## Field-level results

[Annotations](inline-config.cases.json) identify each PO entry, field instance,
expected diagnostic and mutation. The source positions below identify the first
line of msgid text in the frozen reference PO. The original checkout examples
use Bulgarian and French punctuation and a Chinese full stop adjacent to the
assignment. The other originals preserve the literal in
`push.recurseSubmodules=only`.

| Locale | checkout line | recurse line | Original outcomes, each build | Injected, baseline / default / inline |
| --- | ---: | ---: | --- | --- |
| bg | 4460 | 12385 | 2 TN | 2 FN / 2 FN / 2 TP |
| fr | 4136 | 11757 | 2 TN | 2 FN / 2 FN / 2 TP |
| zh_CN | 5025 | 14259 | 2 TN | 2 FN / 2 FN / 2 TP |

For every locale, both `*-valid` cases remained TN and both `*-mutant`
cases changed from FN to TP. Every other confusion-matrix cell was zero
within each group. No FP became TN, no reverse transitions occurred, and no
field attribution was pending. Unit tests additionally exercise `git -c`,
ordinary prose, translated metavariables and ambiguous repeated keys.

## Unlabeled catalog comparison

All 25 comparisons were unchanged, with zero added, removed, changed or pending
diagnostics. Each row gives template coverage and the shared exit code.
Untranslated entries do not contribute to labeled scores. The three reference
catalogs were checked separately from their tracked counterparts.

| Input | Locale | Translated | Missing | Empty | Fuzzy | Obsolete | Extra | Exit |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| fixed | af | 6436 | 116 | 0 | 0 | 0 | 35 | 255 |
| fixed | bg | 6552 | 0 | 0 | 0 | 0 | 0 | 0 |
| fixed | ca | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | de | 5630 | 922 | 0 | 0 | 0 | 189 | 255 |
| fixed | el | 829 | 3195 | 2528 | 0 | 0 | 1006 | 255 |
| fixed | es | 4942 | 1610 | 0 | 0 | 0 | 542 | 255 |
| fixed | fr | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | ga | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | id | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | is | 4 | 6548 | 0 | 0 | 3 | 10 | 255 |
| fixed | it | 4020 | 2532 | 0 | 0 | 184 | 993 | 255 |
| fixed | ko | 2727 | 3825 | 0 | 0 | 0 | 881 | 255 |
| fixed | pl | 4429 | 2123 | 0 | 0 | 259 | 782 | 255 |
| fixed | pt_BR | 6436 | 116 | 0 | 0 | 5 | 35 | 255 |
| fixed | pt_PT | 3867 | 1843 | 840 | 2 | 0 | 573 | 255 |
| fixed | ru | 2836 | 1433 | 2283 | 0 | 0 | 396 | 255 |
| fixed | sv | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | tr | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | uk | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | vi | 5863 | 644 | 45 | 0 | 85 | 157 | 255 |
| fixed | zh_CN | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| fixed | zh_TW | 6271 | 281 | 0 | 0 | 0 | 51 | 255 |
| reference | bg | 6552 | 0 | 0 | 0 | 0 | 0 | 0 |
| reference | fr | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |
| reference | zh_CN | 6436 | 116 | 0 | 0 | 7 | 35 | 255 |

## Reproduction

Use the pinned revisions below and the four reference files verified by
`freeze.py`. Run from this repository. Set `git_po` to the Git localization
checkout, `reference_po` to its reference PO directory and `work` to a
fresh absolute temporary directory. The raw logs, per-case outcomes, binary
digests and commands' elapsed times are retained in the replay output.

```sh
baseline=dcf8e7aa87f75b22179fce333bdfb1b16a979a79
candidate=79ad3857b2d9527095400b883132b4d6f320c1be
git worktree add --detach "$work/base-src" "$baseline"
git worktree add --detach "$work/candidate-src" "$candidate"
(cd "$work/base-src" && go build -o "$work/baseline" .)
(cd "$work/candidate-src" && go build -o "$work/default" . &&
 go build -tags typo_inline_config -o "$work/inline" .)
python3 test/typo-eval/freeze.py "$git_po" "$reference_po" "$work/snapshot"
python3 test/typo-eval/replay.py "$work/snapshot" "$work/results" \
  --baseline "$work/baseline" --candidate "$work/default" \
  --candidate-revision "$candidate" --family inline_config "$work/inline" \
  --cases test/typo-eval/reviews/inline-config.cases.json
```

Tracked corpus revision `417d49fce2fe06cbe57d5e81f450873548de69aa`.
Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and msgfmt 1.0.
Total catalog check times were 9.41 s for baseline, 10.82 s for default,
and 10.87 s for the tagged candidate.
