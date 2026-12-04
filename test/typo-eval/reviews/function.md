# Function calls

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The initial candidate used the `typo_function` build tag. Removing the
parentheses from `parse_one_signature()` in a controlled translation
produces a precise diagnostic. Three Bulgarian messages use quoted
function names in explanatory prose, and their classification is pending.

## Isolated field results

| [Labeled examples](function.cases.json) | Pinned baseline | Previous default | Candidate |
| --- | --- | --- | --- |
| Original bg, fr and zh_CN translations | 6 TN | 6 TN | 6 TN |
| Remove `()` after `parse_one_signature` in the same translations | 3 FN | 3 FN | 3 TP |
| Transpose two letters in `inotify_rm_watch()` | 3 TP | 3 TP | 3 TP |
| Original ga translations with `utime ()` or `uname ()` | 3 TN | 3 TN | 3 TN |
| Original bg translations with quoted bare function names | 3 pending | 3 pending | 3 pending |

The scored denominator is 15 of 18. For the name mutations the isolated
legacy mismatch identifies the two spellings of the same identifier.
For the delimiter mutations the uniquely retained function name locates
the missing pair. The initial candidate misreported the three Irish
messages because it required the opening parenthesis to touch the name.
The revised candidate accepts horizontal space before the pair when
the name matches a source function.

## Full catalog comparison

| Input | Locales | Candidate versus previous default |
| --- | --- | --- |
| Fixed | bg | Three added diagnostics, exit 0 to 255. |
| Fixed | af, ca, de, el, es, fr, ga, id, is, it, ko, pl, pt_BR, pt_PT, ru, sv, tr, uk, vi, zh_CN, zh_TW | Identical diagnostics and exit codes. |
| Reference | bg | The same three added diagnostics, exit 0 to 255. |
| Reference | fr, zh_CN | Identical diagnostics and exit codes. |

The Bulgarian messages render `parse_pack_objects()` as “the function
„parse_pack_objects“” and describe the two `utime()` failures using
„utime“. The identified function survives. Whether the original call
notation is required in these rewrites needs localization review.
The same entries appear in both input sets and count only once in the
field-level totals. No previous pattern diagnostic disappeared.
The [coverage inventory](inline-config.md#unlabeled-catalog-comparison)
lists template alignment and untranslated entries. Earlier enabled rules
already changed the fixed ca, ga, pt_PT, tr and zh_TW catalogs relative
to the pinned baseline.

## Revised candidate

Compare a uniquely paired bare name against call syntax when the source
puts the call in backticks, presents the call on its own, or starts a
diagnostic with the call followed by `returned` or `failed`. A prose
reference to a function can use the name alone. An ambiguous pairing or
a call with arguments leaves the original checks in charge.

The three injected delimiter removals produce three field-specific
warnings. The three identifier mutations are detected and all nine valid
fields pass, including Irish spacing. The three Bulgarian descriptions
of `parse_pack_objects` and `utime` fall outside the evidenced delimiter
contexts. They produce no new warning and retain their pending labels.
All 22 fixed and three reference catalogs have the same output and exit
code as the default at the candidate revision.

## Reproduction

Prepare the [frozen snapshot and pinned baseline](inline-config.md#reproduction).
Build both modes at the qualification commit containing this report.

```sh
candidate=$(git log --diff-filter=A -1 --format=%H -- test/typo-eval/reviews/function.md)
git worktree add --detach "$work/function-src" "$candidate"
(cd "$work/function-src" && go build -o "$work/default" . &&
 go build -tags typo_function -o "$work/function" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/function-results" \
  --baseline "$work/baseline" --candidate "$work/default" \
  --candidate-revision "$candidate" --family function "$work/function" \
  --cases test/typo-eval/reviews/function.cases.json
```

With Go 1.27.4 on darwin/amd64, Git 2.56.1.743.g86e79b2795 and
msgfmt 1.0, the 25 catalog checks took 13.13 s for the pinned baseline,
14.48 s for the previous default and 16.73 s for the corrected candidate.

To repeat the revised run, use the same snapshot, set `work/baseline`
to an untagged build of `d44a640` from the
[remaining-field baseline](remaining-baseline.md), and repeat the above commands
with a fresh worktree and output directory. Set the revision before
creating the worktree:

```sh
candidate=$(git log --reverse --format=%H -S'func TestFunctionProseFallback(' -- util/check-po-function_test.go | head -1)
```

## Default enablement

The untagged CLI and the revised candidate at `8af7ef0` detected the
three injected missing parentheses and the three identifier mutations.
All nine valid fields passed. The three Bulgarian prose cases produced
no new diagnostics and retain their pending classification. The two
builds returned identical logs and exit codes for all 22 fixed and
three reference catalogs.

To repeat this comparison, reuse the revised tagged binary and the
remaining-field baseline from the previous section.

```sh
promoted=$(git log --reverse --format=%H -S'func TestDefaultFunctionCheck(' -- util/check-po-function_test.go | head -1)
git worktree add --detach "$work/function-promoted-src" "$promoted"
(cd "$work/function-promoted-src" && go build -o "$work/function-promoted" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/function-promotion" \
  --baseline "$work/baseline" --candidate "$work/function-promoted" \
  --candidate-revision "$promoted" --family function "$work/function" \
  --cases test/typo-eval/reviews/function.cases.json
diff -r "$work/function-promotion/candidate" "$work/function-promotion/function"
(cd "$work/function-promoted-src" && make test)
```
