# Git format atoms

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Keep this rule behind the `typo_format_atom` build tag. Isolated French
and Chinese mutations receive precise field diagnostics. Two Bulgarian
mutations still produce both a field diagnostic and a legacy mismatch
with a range flagged for review.

## Isolated field results

| [Labeled cases](format-atom.cases.json) | Pinned baseline | Previous default | Format atom candidate |
| --- | --- | --- | --- |
| Original bg, fr and zh_CN translations | 6 TN | 6 TN | 6 TN |
| Mutated atom name or fixed parameter, fr and zh_CN | 4 TP | 4 TP | 4 TP |
| Mutated atom name or fixed parameter, bg | 2 TP | 2 TP | 2 pending |

Each reference locale supplies two original entries with corresponding
single-field mutations. One changes the name `color` to `colr`, the other
changes `key` to `keey` inside `%%(trailers:key=<value>)`. The old token
pair uniquely identifies the injected error in each isolated entry.
The Bulgarian translations use the bare metavariables `ЦВЯТ` and
`ЕПИЛОГ`. Their normalized legacy tokens omit the metavariable. Both
mutations emit the expected field diagnostic, but range ownership with
the legacy mismatch remains unresolved. The candidate denominator is 10
of 12. No previously missed error was confirmed in these samples.

## Full catalog comparison

| Input | Locales | Candidate versus previous default |
| --- | --- | --- |
| Fixed | af, bg, ca, de, el, es, fr, ga, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical pattern and other diagnostics, and identical exit codes, in all 22 catalogs. |
| Reference | bg, fr, zh_CN | Identical diagnostics and exit codes in all three catalogs. |

The fixed catalogs for ca, ga, pt_PT, tr and zh_TW retain the differences
from the pinned baseline recorded in earlier rule reviews. The
[coverage inventory](inline-config.md#unlabeled-catalog-comparison) records
the translated, missing, fuzzy and empty entries for each input.

## Reproduction

Prepare the [frozen snapshot and pinned baseline](inline-config.md#reproduction).

```sh
candidate=a6aa34199c8003ee94868767d69c8d9091d44db3
git worktree add --detach "$work/format-atom-src" "$candidate"
(cd "$work/format-atom-src" && go build -o "$work/default" . &&
 go build -tags typo_format_atom -o "$work/format-atom" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/format-atom-results" \
  --baseline "$work/baseline" --candidate "$work/default" \
  --candidate-revision "$candidate" --family format_atom "$work/format-atom" \
  --cases test/typo-eval/reviews/format-atom.cases.json
```

With Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the catalog runs took 13.30 s for the pinned baseline,
15.98 s for the previous default and 15.74 s for the format atom build.
