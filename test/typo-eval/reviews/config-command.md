# Configuration command review

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable the rule for assignments in `git config` and `git config set`.
The candidate detected three previously unreported errors in the frozen
catalogs and detected all six injected value translations. All six original
reference examples passed the field check.

## Labeled fields

Each of the [15 annotations](config-command.cases.json) identifies a single
field and expected error. The reference pairs use two instructions from the
template: `git config pull.ff only` in the divergent-branches advice and
`git config set advice.ignoredHook false` in the ignored-hook warning.
The first instruction occurs alongside two other commands and localized
comments. The second uses localized punctuation or an indented command.

| Input | Locale | Cases | Baseline | Previous default | Candidate |
| --- | --- | ---: | --- | --- | --- |
| Reference originals | bg, fr, zh_CN | 2 per locale | 2 TN each | 2 TN each | 2 TN each |
| Injected values | bg, fr, zh_CN | 2 per locale | 2 FN each | 2 FN each | 2 TP each |
| Tracked originals | ga | 2 | 2 FN | 2 FN | 2 TP |
| Tracked original | pt_PT | 1 | 1 FN | 1 FN | 1 TP |

Every other matrix cell was zero. No FP became TN, no field regressed and
no attribution was pending. The three real fixes were also corroborated in
isolated replay of the original entries.

## Full catalog differences

| Input | Locale | Added | Removed | Changed | Adjudication |
| --- | --- | ---: | ---: | ---: | --- |
| Fixed | ga | 2 | 0 | 0 | Both correct. `fetch.showForcedUpdates false` became `bréaga` and `extensions.submodulePathConfig true` became `fíor`. Git expects a boolean argument. |
| Fixed | pt_PT | 1 | 0 | 0 | Correct. The translated command sets `fetch.showForcedUpdates true`, reversing the instruction to disable the check. |
| Fixed | af, bg, ca, de, el, es, fr, id, is, it, ko, pl, pt_BR, ru, sv, tr, uk, vi, zh_CN, zh_TW | 0 | 0 | 0 | Identical diagnostics for each locale. |
| Reference | bg, fr, zh_CN | 0 | 0 | 0 | Identical diagnostics for each locale. |

Other diagnostics and exit codes matched across builds in all 25 catalogs.
The two catalogs with new findings already exited 255 for other checks.
The remaining coverage totals match the [frozen catalog inventory](inline-config.md#unlabeled-catalog-comparison).
Only the individually annotated fields contribute to the matrix.

## Reproduction

Prepare the baseline binary and frozen snapshot with the
[inline assignment reproduction commands](inline-config.md#reproduction).
Use a fresh output directory. The candidate and default binaries below
must both come from the exact pre-promotion revision.

```sh
candidate=942cc9638bfdac80823cdef09832cc710667a406
git worktree add --detach "$work/config-src" "$candidate"
(cd "$work/config-src" && go build -o "$work/config-default" . &&
 go build -tags typo_config_command -o "$work/config-command" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/config-results" \
  --baseline "$work/baseline" --candidate "$work/config-default" \
  --candidate-revision "$candidate" --family config_command "$work/config-command" \
  --cases test/typo-eval/reviews/config-command.cases.json
```

Go 1.27.4 (darwin/amd64), Git 2.56.1.743.g86e79b2795 and msgfmt 1.0
were used. The 25 catalog checks took 10.33 s for the pinned baseline,
10.33 s for the previous default and 10.78 s for the candidate.
A second replay using the promoted default binary reproduced the tagged
candidate's catalog sections, exit codes and all 15 isolated field results.
