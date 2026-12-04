# Long option values

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable the long option value checks by default. The Bulgarian reference
translation of `--filter=blob:limit=<n>` uses `БРОЙ` and passes. The
language dictionary authorizes that spelling for a metavar in the paired
source example. A fixed numeric limit and a quoted suffix still receive
a diagnostic when changed.

## Labeled fields

The [18 annotations](long-option.cases.json) pair each original with a
single change in the same translated command. Each locale has three
correct originals and three mutants. The following counts apply per locale
for bg, fr and zh_CN.

| Field and input | Pinned baseline | Previous default | Promoted default |
| --- | --- | --- | --- |
| Three original values | 3 TN | 3 TN | 3 TN |
| `diff` changed to `diif` | 1 TP | 1 TP | 1 TP |
| Limit metavar changed to `BROJ` | 1 TP | 1 TP | 1 TP |
| `on-demand` changed to `on-demond` | 1 FN | 1 FN | 1 TP |

The legacy diagnostics for the patch format and blob limit had a unique
target in each isolated mutant. Their new diagnostics name the option
and its expected and observed values. Across the three locales there were
three FN → TP transitions, zero FP → TN transitions, zero regressions and
zero pending fields. All nine original translations passed in both versions.

## Full catalog differences

| Input | Locales | Added, removed or changed diagnostics |
| --- | --- | --- |
| Fixed | af, bg, ca, de, el, es, fr, ga, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | 0 |
| Reference | bg, fr, zh_CN | 0 |

Comparing the candidate with the previous default, all pattern sections,
other sections and exit codes matched in all 25 runs. Relative to the
pinned baseline, the default already included the three adjudicated
[config command findings](config-command.md). Coverage for these same inputs
is in the [snapshot inventory](inline-config.md#unlabeled-catalog-comparison).
The promoted default matched the tagged candidate on all catalog sections,
exit codes and isolated results. The normal integration suite passed,
including the historical Bulgarian and French fixtures.

## Reproduction

Prepare the snapshot and pinned baseline with the [replay
instructions](inline-config.md#reproduction). Run from this repository.

```sh
candidate=bf88147132cf5f9dc2105bb8c043187d0b4f46e2
git worktree add --detach "$work/long-src" "$candidate"
(cd "$work/long-src" && go build -o "$work/long-default" . &&
 go build -tags typo_long_option -o "$work/long-candidate" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/long-results" \
  --baseline "$work/baseline" --candidate "$work/long-default" \
  --candidate-revision "$candidate" --family long_option "$work/long-candidate" \
  --cases test/typo-eval/reviews/long-option.cases.json
```

Using Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the 25 catalog checks took 9.92 s for the pinned baseline,
10.36 s for the previous default, 10.78 s for the tagged candidate and
11.89 s for the promoted default.
