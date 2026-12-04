# Refspec separators

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The default CLI checks refspec separators. It detects a deleted colon in
`git push %s HEAD:%s` in all three reference languages. Removing the
colon in a qualified mapping also produces a legacy namespace diagnostic.
The two diagnostics have different field boundaries and the checker
cannot establish whether to suppress the legacy one.

## Labeled fields

The [12 annotations](refspec.cases.json) use two source messages from
`po/git.pot`. Each mutant deletes exactly one colon in the original
translation. Each row gives the result for **each** of bg, fr and zh_CN.

| Field and input | Pinned baseline | Previous default | Tagged candidate |
| --- | --- | --- | --- |
| Original push command and original qualified mapping | 2 TN | 2 TN | 2 TN |
| `HEAD:%s` changed to `HEAD%s` in the push command | FN | FN | TP |
| `%s:refs/heads/%s` changed to `%srefs/heads/%s` | pending | pending | pending |

The three push mutants went from FN to TP. Six valid translations
remained TN, with no FP or reverse transitions among the nine scored
fields. For each pending mutant the isolated legacy run reported
`mismatched patterns: refs/heads/` although the namespace bytes remain
intact. The tagged run retained that warning and reported the missing
separator. Counting the old warning as a hit on the colon would assign it
a field absent from its output. The three pending cases stay outside
the scored denominator until the overlap can be resolved.

## Full catalog comparison

| Input | Locales | Added, removed or changed diagnostics from the previous default |
| --- | --- | ---: |
| Fixed | af, bg, ca, de, el, es, fr, ga, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | 0 |
| Reference | bg, fr, zh_CN | 0 |

All 25 pairs had matching pattern sections, other diagnostics and exit
codes. Relative to the pinned baseline, the only differences were the
three previously adjudicated [config command findings](config-command.md)
in ga and pt_PT. The [coverage inventory](inline-config.md#unlabeled-catalog-comparison)
lists translated, missing, fuzzy and other entries for the same snapshot.

## Positional arguments and repeated examples

The revised tagged candidate pairs equivalent string arguments when a
translator reorders two push examples and uses positional arguments. For
example, in `git push r HEAD:%s or git push r HEAD:%s`, the intact
`HEAD:%2$s` can be paired first, leaving `HEAD%1$s` as the unique
mapping with a missing colon. Localized destination names are allowed.
A regression test also checks the qualified mapping independently.
Deleting its colon still gives both the separator diagnostic and the
legacy namespace diagnostic.

Against the default at `b274db4`, the revised candidate recovered the
three labeled push mutants, kept the six valid translations clean and
left the three qualified mutants pending for historical attribution.
All 25 full-catalog logs and exit codes agreed with that default.

## Default enablement

The untagged CLI and the revised tagged candidate at `49f75e6` both
detected the three injected push errors. All six valid fields passed.
The three qualified mutants retained their separate separator and legacy
namespace warnings and their pending attribution. All 22 fixed and three
reference catalog logs and exit codes matched between the two builds.

## Reproduction

Prepare the frozen snapshot and pinned baseline following the
[replay instructions](inline-config.md#reproduction). From this repository:

```sh
# For the initial run, use 292ae052bfbaa14542e5ca2f313ff1d9a411105a.
candidate=$(git log --reverse --format=%H -S'func TestRefspecQualifiedAttribution(' -- util/check-po-refspec_test.go | head -1)
git worktree add --detach "$work/refspec-src" "$candidate"
(cd "$work/refspec-src" && go build -o "$work/refspec-default" . &&
 go build -tags typo_refspec -o "$work/refspec-candidate" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/refspec-results" \
  --baseline "$work/baseline" --candidate "$work/refspec-default" \
  --candidate-revision "$candidate" --family refspec "$work/refspec-candidate" \
  --cases test/typo-eval/reviews/refspec.cases.json
```

With Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the catalog checks took 9.94 s on the pinned baseline,
12.23 s on the previous default and 13.14 s on the tagged candidate.

To reproduce the default comparison, reuse the snapshot and tagged
candidate from the revised candidate run above.

```sh
promoted=$(git log --reverse --format=%H -S'func TestDefaultRefspecCheck(' -- util/check-po-refspec_test.go | head -1)
git worktree add --detach "$work/refspec-promoted-src" "$promoted"
(cd "$work/refspec-promoted-src" && go build -o "$work/promoted" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/refspec-promotion" \
  --baseline "$work/baseline" --candidate "$work/promoted" \
  --candidate-revision "$promoted" --family refspec "$work/refspec-candidate" \
  --cases test/typo-eval/reviews/refspec.cases.json
diff -r "$work/refspec-promotion/candidate" "$work/refspec-promotion/refspec"
(cd "$work/refspec-promoted-src" && make test)
```
