# Git transport schemes

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable the transport rule for `git://`, `file://` and `ssh://`. It compares
the scheme and delimiter. Sample hosts and repository paths may be localized.
When two examples retain distinct endpoints, those endpoints identify the
corresponding schemes even if the examples are reordered.

## Isolated field results

| [Labeled fields](transport.cases.json) | Pinned baseline | Previous default | Transport candidate |
| --- | --- | --- | --- |
| bg, fr, zh_CN original translations, two per locale | 6 TN | 6 TN | 6 TN |
| bg, fr, zh_CN single-field mutations, two per locale | 6 FN | 6 FN | 6 TP |
| ga original local clone instruction | 1 FN | 1 FN | 1 TP |

The mutations change `git://` to `gitx://` or drop a slash from `file://`.
In the Irish catalog the instruction to clone using `file://` says
`comhad://`, which names a different transport. The previous default
did not report this field. All 13 cases were attributable. There were
no false positives, reverse transitions or pending cases.

## Full catalog comparison

| Input | Locale | Change from previous default |
| --- | --- | --- |
| Fixed | ga | One new transport diagnostic for `comhad://`, reproduced in isolation above. |
| Fixed | af, bg, ca, de, el, es, fr, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical diagnostic sections and exit codes in every catalog. |
| Reference | bg, fr, zh_CN | Identical diagnostic sections and exit codes in each saved local translation. |

No existing diagnostic disappeared or changed. All catalog exit codes
matched. The differences between the pinned baseline and previous default
in ca, ga, pt_PT, tr and zh_TW are covered by the
[config command](config-command.md), [pathspec](pathspec.md) and
[fixed path](fixed-path.md) reviews. See the
[snapshot inventory](inline-config.md#unlabeled-catalog-comparison) for
per-locale translation coverage.

## Reproduction

Prepare the [snapshot and pinned baseline](inline-config.md#reproduction).

```sh
candidate=61e54f7a65fc28a07b3c3d2488c858e0f29945a0
git worktree add --detach "$work/transport-src" "$candidate"
(cd "$work/transport-src" && go build -o "$work/transport-default" . &&
 go build -tags typo_transport -o "$work/transport-candidate" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/transport-results" \
  --baseline "$work/baseline" --candidate "$work/transport-default" \
  --candidate-revision "$candidate" --family transport "$work/transport-candidate" \
  --cases test/typo-eval/reviews/transport.cases.json
```

With Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and msgfmt 1.0,
the 25 catalog checks took 12.78 s for the pinned baseline, 13.41 s for the
previous default and 13.33 s for the candidate. The promoted default took
14.46 s and reproduced the candidate's diagnostic sections, exit codes and
all 13 isolated field outcomes.
