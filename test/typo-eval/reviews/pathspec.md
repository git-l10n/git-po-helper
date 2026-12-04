# Pathspec root selector and magic keyword

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

Enable field checks for the root selector in `git restore` examples and
the literal name in `pathspec magic 'prefix'`. Ordinary prose containing
`prefix` and the directory portion of other pathspecs remain translatable.

## Isolated field results

The [16 annotations](pathspec.cases.json) cover the original translations,
single-field changes in those translations and four errors in tracked PO
files. Each localized mutant changes the root selector to `.` or translates
the magic name. The old checker missed both kinds of errors.

| Cases | Pinned baseline | Previous default | Candidate |
| --- | --- | --- | --- |
| bg, fr, zh_CN original references, two per locale | 6 TN | 6 TN | 6 TN |
| bg, fr, zh_CN injected errors, two per locale | 6 FN | 6 FN | 6 TP |
| ca, ga, tr, zh_TW tracked originals, one per locale | 4 FN | 4 FN | 4 TP |

All 16 fields were attributable. Ten false negatives became true positives.
There were zero false positives and zero reverse transitions.

## Full catalog comparison

| Input | Locale | New diagnostic and adjudication |
| --- | --- | --- |
| Fixed | ca | `git restore --staged :/n` names a path under the repository root. The source selects the whole repository with `:/`. |
| Fixed | ga | The translated name `réimír` fails to identify the pathspec magic keyword `prefix`. |
| Fixed | tr | The recovery command ends at `--source=HEAD`, omitting its root operand. |
| Fixed | zh_TW | The translated diagnostic explains the prefix in Chinese and omits the literal name `prefix`. |
| Fixed | af, bg, de, el, es, fr, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, uk, vi, zh_CN | No differences in any catalog. |
| Reference | bg, fr, zh_CN | No differences in any catalog. |

The candidate added these four diagnostics relative to the previous default.
No diagnostic disappeared or changed. Other checks and exit codes matched
across all 25 inputs. The pinned baseline additionally lacks the three
previously adjudicated [configuration command findings](config-command.md).
See the [coverage inventory](inline-config.md#unlabeled-catalog-comparison)
for the translated, missing and other entries in this snapshot.

The historical Simplified Chinese integration fixtures also translate
`prefix` in full. Both fixture revisions reproduce the missing keyword in
the original diagnostic, including when location comments are stripped.

## Reproduction

Prepare the [frozen input and pinned baseline](inline-config.md#reproduction).
Build the previous default and tagged candidate at the same revision.

```sh
candidate=2597493c1939039df5ee551876d29bde05ea19d3
git worktree add --detach "$work/pathspec-src" "$candidate"
(cd "$work/pathspec-src" && go build -o "$work/pathspec-default" . &&
 go build -tags typo_pathspec -o "$work/pathspec-candidate" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/pathspec-results" \
  --baseline "$work/baseline" --candidate "$work/pathspec-default" \
  --candidate-revision "$candidate" --family pathspec "$work/pathspec-candidate" \
  --cases test/typo-eval/reviews/pathspec.cases.json
```

With Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the 25 catalogs took 9.52 s for the pinned baseline,
11.30 s for the previous default and 11.59 s for the tagged candidate.
The promoted default took 13.39 s and reproduced the tagged candidate's
diagnostics, exit codes and all 16 isolated field results.
