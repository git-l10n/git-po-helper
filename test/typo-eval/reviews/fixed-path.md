# Fixed Git paths

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable checks for `.gitattributes`, the components of
`.git/objects/info/alternates` and the fixed portion of
`<directory>/.git/`. The leading directory can be translated.

## Isolated field results

| [Annotated fields](fixed-path.cases.json) | Pinned baseline | Previous default | Candidate |
| --- | --- | --- | --- |
| bg, fr, zh_CN original translations, three per locale | 9 TN | 9 TN | 9 TN |
| bg, fr, zh_CN single-field mutants, two per locale | 6 FN | 6 FN | 6 TP |
| ga original translations, two distinct entries | 2 FN | 2 FN | 2 TP |

The mutations misspell the attributes filename or the final component
of the alternates path. The nine controls include directory arguments
translated in all three languages. All 17 outcomes could be attributed
to the labeled field. No false positives or reverse transitions occurred.

## Full catalog comparison

| Input | Locale | Change relative to the previous default |
| --- | --- | --- |
| Fixed | ga | Two new diagnostics. In the working-directory instruction, `léite.gitattributs` omits the exact filename. In the index instruction, the separate filename `.gitattributs` is misspelled. |
| Fixed | af, bg, ca, de, el, es, fr, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical diagnostics in every catalog. The two Korean uses of `.gitattributes` followed by an object particle produce no finding. |
| Reference | bg, fr, zh_CN | Identical diagnostics in every catalog. |

No diagnostic disappeared or changed and all exit codes matched.
Differences already present between the pinned baseline and the previous
default are recorded in the [config command](config-command.md) and
[pathspec](pathspec.md) reviews. The [snapshot inventory](inline-config.md#unlabeled-catalog-comparison)
records translation coverage separately from field outcomes.

## Reproduction

Prepare the [snapshot and baseline](inline-config.md#reproduction).
Build the previous default and the fixed-path candidate at the same revision.

```sh
candidate=0d28fdfb2bf622adc65bd2d96e87efd484776dd5
git worktree add --detach "$work/path-src" "$candidate"
(cd "$work/path-src" && go build -o "$work/path-default" . &&
 go build -tags typo_fixed_path -o "$work/path-candidate" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/path-results" \
  --baseline "$work/baseline" --candidate "$work/path-default" \
  --candidate-revision "$candidate" --family fixed_path "$work/path-candidate" \
  --cases test/typo-eval/reviews/fixed-path.cases.json
```

With Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the 25 catalog checks took 11.08 s for the pinned baseline,
11.92 s for the previous default and 12.18 s for the tagged candidate.
The promoted default reproduced the candidate's catalog sections,
exit codes and isolated field outcomes.
