# Dynamic configuration keys

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The default checker compares dynamic configuration keys.
It detects a real Vietnamese configuration error and three injected argument
swaps. The initial candidate reported overlapping diagnostics for three other injected examples
at the boundary between a printf slot and a configuration variable.

## Labeled fields

The [13 annotations](dynamic-config.cases.json) identify the field,
occurrence and expected error in each isolated entry. The first three rows
below give the result **per locale** for bg, fr and zh_CN.

| Fields | Cases | Pinned baseline | Previous default | Tagged candidate |
| --- | ---: | --- | --- | --- |
| Original remote variable and branch subsection | 2 per locale | 2 TN | 2 TN | 2 TN |
| Injected swap of the branch-name and options arguments | 1 per locale | FN | FN | TP |
| Injected change to the variable in the second remote example | 1 per locale | TP | TP | Pending |
| Original Vietnamese branch section | 1 | FN | FN | TP |

Across the ten commonly decidable cases, four FN became TP and six TN
stayed TN. There were zero FP to TN changes and zero reverse transitions.
In the swap cases the translation still supplies two valid strings to
printf, but uses the options string as the branch subsection.

Each remote mutation changes only the command's second occurrence of
`remote.%s.followRemoteHEAD` to `remote.%s.followHEAD`. The old checker
reports the unique new token `s.followHEAD`. The candidate identifies the
wrong variable, retains the old finding and emits
`field overlap needs review: s.followHEAD`. The old token starts inside
the format slot and extends through the neighboring variable. Neither
field owns the whole token. The three initial candidate results stayed outside
the scored denominator until the checker can establish shared ownership
without suppressing unrelated legacy findings.

## Follow-up on overlapping diagnostics

The ownership check pairs the repeated key instances and compares the
argument bound to the subsection. When only the variable in the second
`remote.%s.followRemoteHEAD` changes, the variable rule can explain the
legacy token from the final `s` of that slot through the end of the key.
The revised candidate emits a single variable diagnostic in bg, fr and
zh_CN. An unpaired key, a different argument binding or an independent
occurrence of the same token retains its legacy diagnostic.

The revised candidate scored 7 TP and 6 TN across all 13 fields. The
untagged parent scored 3 TP, 4 FN and 6 TN. Of the four recovered
errors, one comes from the Vietnamese catalog and three from injected
argument swaps. Among the 25 catalogs, only the confirmed Vietnamese
section changed the pattern output. All other sections and exit codes
agreed with the untagged parent.

## Full catalog differences

| Input | Locale | Added | Removed | Changed | Adjudication against the previous default |
| --- | --- | ---: | ---: | ---: | --- |
| Fixed | vi | 1 | 0 | 0 | Confirmed error. The command fragment `branch.%s.rebase=%s` appears as `lý.%s.rebase=%s` after the word for branch moved into the prose. |
| Fixed | af, bg, ca, de, el, es, fr, ga, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, zh_CN, zh_TW | 0 | 0 | 0 | Identical pattern diagnostics for each locale. |
| Reference | bg, fr, zh_CN | 0 | 0 | 0 | Identical pattern diagnostics for each locale. |

The pinned baseline comparison also contains the three previously
adjudicated [configuration command errors](config-command.md) in ga
and pt_PT. Other diagnostic sections and exit codes agree across all
three builds for all 25 catalogs. The Vietnamese catalog already exited
255. See the [coverage inventory](inline-config.md#unlabeled-catalog-comparison)
for missing, fuzzy and obsolete entries.

## Default enablement

With the default CLI, the Vietnamese section error and the three injected
argument swaps now produce field-specific diagnostics. The three
second-occurrence variable errors each produce one finding. All six
valid controls pass, giving 7 TP and 6 TN. The default and revised
candidate produce identical diagnostic logs and exit codes for the 22
fixed catalogs and the three reference catalogs.

## Reproduction

Prepare the pinned baseline and frozen snapshot using the
[inline configuration instructions](inline-config.md#reproduction).
Build both executables at the ownership fix and replay into a fresh
directory. For the initial candidate, set `candidate` to
`d9716cbab9f0fe0ca8cd739d5afd37c9c79e52b9` instead.

```sh
candidate=$(git log --reverse --format=%H -S'func TestDynamicConfigLegacyOverlap(' -- util/check-po-dynamic-config_test.go | head -1)
git worktree add --detach "$work/dynamic-src" "$candidate"
(cd "$work/dynamic-src" && go build -o "$work/dynamic-default" . &&
 go build -tags typo_dynamic_config -o "$work/dynamic" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/dynamic-results" \
  --baseline "$work/baseline" --candidate "$work/dynamic-default" \
  --candidate-revision "$candidate" --family dynamic_config "$work/dynamic" \
  --cases test/typo-eval/reviews/dynamic-config.cases.json
```

The 25 checks took 11.44 s for the baseline, 12.00 s for the previous
default and 13.00 s for the tagged candidate. The replay recorded Go
1.27.4 (darwin/amd64), Git 2.56.1.743.g86e79b2795 and msgfmt 1.0.

To verify default enablement, reuse the frozen snapshot, pinned baseline
and revised tagged candidate above:

```sh
promoted=$(git log --reverse --format=%H -S'func TestDefaultDynamicConfigCheck(' -- util/check-po-dynamic-config_test.go | head -1)
git worktree add --detach "$work/dynamic-promoted-src" "$promoted"
(cd "$work/dynamic-promoted-src" && go build -o "$work/promoted" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/dynamic-promotion" \
  --baseline "$work/baseline" --candidate "$work/promoted" \
  --candidate-revision "$promoted" --family dynamic_config "$work/dynamic" \
  --cases test/typo-eval/reviews/dynamic-config.cases.json
diff -r "$work/dynamic-promotion/candidate" "$work/dynamic-promotion/dynamic_config"
(cd "$work/dynamic-promoted-src" && make test)
```
