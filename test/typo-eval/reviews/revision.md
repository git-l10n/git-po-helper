# References and revision expressions

Keep the rule behind the `typo_revision` build tag. It finds two
previously undetected errors in published catalogs, including a Korean
instruction that changes the target of `git reset`. In four labeled
examples the namespace diagnostic overlaps a legacy whole-path finding.

## Labeled fields

The [16 annotations](revision.cases.json) include four original errors
from the fixed catalogs and twelve reference controls and mutations.

| Field or mutation | Cases | Pinned baseline | Previous default | Tagged candidate |
| --- | ---: | --- | --- | --- |
| Unmodified peel expression and remote namespace in bg, fr, zh_CN | 6 | 6 TN | 6 TN | 6 TN |
| `HEAD^{tree}` changed to `HEAD^{arbre}` in bg, fr, zh_CN | 3 | 3 FN | 3 FN | 3 TP |
| `refs/remotes/` changed to `refs/remotse/` in bg, fr, zh_CN | 3 | 3 TP | 3 TP | 3 pending |
| Original revision operators in ga and ko | 2 | 2 FN | 2 FN | 2 TP |
| Original prefetch namespace in es | 1 | TP | TP | TP |
| Original translated remote namespace in es | 1 | TP | TP | Pending |

Across the twelve cases with a verdict in both versions, five FN became
TP, one TP remained TP and six TN remained TN. There were zero FP-to-TN or reverse
transitions. In each pending case the older check points to a unique
misspelled namespace in the isolated entry. The candidate points to
that namespace and retains the legacy finding for the whole path. The
remote-name metavar also changed spelling during translation, preventing
the checker from establishing that the narrower field accounts for the
entire token. Its overlap warning keeps these cases out of the scored
candidate denominator.

## Full catalog differences

| Input | Locales | Candidate evidence against the previous default |
| --- | --- | --- |
| Fixed | es | Two existing errors. The `refs/preferch/` typo gains a field-specific diagnosis in place of the legacy whole-path mismatch. The translated namespace `remotos` gains a specialized finding and an overlap warning alongside the legacy mismatch. |
| Fixed | ga | One new error. The inserted spaces in `HEAD ^ {tree}` detach the peel operator from its operand. |
| Fixed | ko | One new error. The instruction to remove the commit uses `git reset HEAD` in place of `git reset HEAD^`. |
| Fixed | af, bg, ca, de, el, fr, id, is, it, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical pattern diagnostics in each catalog. |
| Reference | bg, fr, zh_CN | Identical pattern diagnostics in each catalog. |

All 25 catalogs retained their other diagnostic sections and exit codes.
The pinned baseline comparison additionally includes the three previously
reviewed [configuration command errors](config-command.md). See the
[snapshot coverage inventory](inline-config.md#unlabeled-catalog-comparison)
for the individual translation counts and statuses.

## Reproduction

Prepare the pinned baseline and frozen snapshot using the
[replay instructions](inline-config.md#reproduction). From this repository
build the previous default and the tagged candidate at the same revision.

```sh
candidate=01fe189160304a72e9bdb22f5114916973fb9d0b
git worktree add --detach "$work/revision-src" "$candidate"
(cd "$work/revision-src" && go build -o "$work/revision-default" . &&
 go build -tags typo_revision -o "$work/revision-tagged" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/revision-results" \
  --baseline "$work/baseline" --candidate "$work/revision-default" \
  --candidate-revision "$candidate" --family revision "$work/revision-tagged" \
  --cases test/typo-eval/reviews/revision.cases.json
```

The 25 catalog runs took 9.66 s for the pinned baseline, 10.42 s for
the previous default and 10.44 s for the tagged candidate with Go 1.27.4
on darwin/amd64, Git 2.56.1.743.g86e79b2795 and msgfmt 1.0.
