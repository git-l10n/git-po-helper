# Interactive rebase instructions

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable checks for the alias and action at the start of each instruction in
Git's interactive rebase help table. The source identifies the command
and its alias. Translators can reorder complete rows, translate operands
and explanations, and use localized punctuation.

## Isolated field results

| [Labeled fields](rebase.cases.json) | Pinned baseline | Previous default | Rebase candidate |
| --- | --- | --- | --- |
| Original bg, fr and zh_CN aliases and actions | 6 TN | 6 TN | 6 TN |
| Single-field mutations in these translations | 6 FN | 6 FN | 6 TP |
| Existing incorrect ga actions and pt_PT alias | 9 FN | 9 FN | 9 TP |

In each reference locale, one mutation changes `pick` to `pik`, and one
changes the alias for `reword` from `r` to `z`. Each Irish case isolates
the complete table and identifies one action. Its annotation names the
seven other action diagnostics so they cannot conceal a missed field.

## Full catalog comparison

| Input | Locale | Change from previous default |
| --- | --- | --- |
| Fixed | ga | Eight translated action names in the help table, listed below. |
| Fixed | pt_PT | The alias of `merge` is printed as `n` in place of `m`. |
| Fixed | af, bg, ca, de, el, es, fr, id, is, it, ko, pl, pt_BR, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical diagnostic sections and exit codes for every catalog. |
| Reference | bg, fr, zh_CN | Identical diagnostic sections and exit codes for all three catalogs. |

| Fixed ga action | Printed command |
| --- | --- |
| pick | pioc |
| reword | athfhocal |
| edit | eagarthóire |
| break | briseadh |
| drop | titim |
| label | lipéad |
| reset | athshocraigh |
| merge | cumaisc |

These nine fields account for all new diagnostics. Every existing
diagnostic and exit code persisted. Earlier baseline differences in ca,
ga, pt_PT, tr and zh_TW are documented in the previous rule reviews.
The [coverage inventory](inline-config.md#unlabeled-catalog-comparison)
lists fuzzy, empty and missing entries separately for each input.

## Reproduction

Prepare the [frozen snapshot and pinned baseline](inline-config.md#reproduction).

```sh
candidate=e8007b17045dae8c06d948efbe49008e3e38ca5a
git worktree add --detach "$work/rebase-src" "$candidate"
(cd "$work/rebase-src" && go build -o "$work/default" . &&
 go build -tags typo_rebase -o "$work/rebase" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/rebase-results" \
  --baseline "$work/baseline" --candidate "$work/default" \
  --candidate-revision "$candidate" --family rebase "$work/rebase" \
  --cases test/typo-eval/reviews/rebase.cases.json
```

On darwin/amd64 with Go 1.27.4, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the 25 catalog checks took 12.54 s for the baseline,
13.51 s for the previous default and 13.57 s for the candidate. The
promoted default took 14.66 s and reproduced all candidate diagnostic
sections, exit codes and 21 isolated outcomes.
