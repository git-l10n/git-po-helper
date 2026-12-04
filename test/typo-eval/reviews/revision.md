# References and revision expressions

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The first candidate used the `typo_revision` build tag. It found two
previously undetected errors in published catalogs, including a Korean
instruction that changes the target of `git reset`. In four labeled
examples its namespace diagnostic overlapped a legacy whole-path finding.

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

## Remote namespace ownership replay

The revised tagged checker reports one namespace finding for each of
`bg-namespace-mutant`, `fr-namespace-mutant`, `zh_CN-namespace-mutant`
and `es-remotos-namespace`. In each paired path, the terminal `HEAD`
is identical and both remote components normalize to the same metavar.
The Bulgarian dictionary preserves the byte origins of the surrounding
slashes when converting `ИМЕ`. A changed concrete remote, a changed
leaf or an unrecognized suffix still permits the legacy finding.

| Checker | TP | FP | FN | TN | Pending |
| --- | ---: | ---: | ---: | ---: | ---: |
| Pinned baseline and pre-promotion default | 5 | 0 | 5 | 6 | 0 |
| Original tagged candidate | 6 | 0 | 0 | 6 | 4 |
| Revised tagged candidate | 10 | 0 | 0 | 6 | 0 |

Against the pre-promotion default, the 25 full catalog runs differed
only in the pattern sections for fixed es, ga and ko. The two Spanish
namespaces gained field-specific findings. The Irish detached peel and
the Korean missing parent operator were newly detected. The independent
zh_TW CLI control passed for `HEAD^{tree}` and exited 255 for
`HEAD^{arbre}` with the expected peel finding.

## Default enablement

The untagged checker detects all five previously missed fields. They
are the original `ga-head-peel` and `ko-git-parent`, and the three
`*-peel-mutant` substitutions in bg, fr and zh_CN. Across all 16
annotations the default has 10 TP and 6 TN. Each of the four historical
namespace overlaps produces a single finding. The 22 fixed and three
reference catalog logs match the revised tagged checker. The untagged
zh_TW check accepts `HEAD^{tree}` (exit 0) and rejects `HEAD^{arbre}`
with a peel diagnostic (exit 255).

Older integration catalogs also contain `--source=HEAD` changed to
bare `HEAD`, and `refs/heads/` with its trailing slash removed.
In both cases the revision field itself agrees. The enclosing token
retains its legacy warning with no added overlap warning. The older
Chinese, Portuguese and Spanish examples receive field-specific messages,
and the Korean fixture reports the missing parent operator.

## Reproduction

Prepare the pinned baseline and frozen snapshot using the
[replay instructions](inline-config.md#reproduction). From this repository
build the default and tagged candidate from the remote ownership change.
For the initial evaluation, replace the following candidate assignment
with `candidate=01fe189160304a72e9bdb22f5114916973fb9d0b`.

```sh
candidate=$(git log --reverse --format=%H -S'func TestRemoteNamespaceLegacyCoverage(' -- util/check-po-revision_test.go | head -1)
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

To reproduce default enablement, reuse the remote ownership candidate
and frozen snapshot above:

```sh
promoted=$(git log --reverse --format=%H -S'func TestDefaultRevisionCheck(' -- util/check-po-revision_test.go | head -1)
git worktree add --detach "$work/revision-promoted-src" "$promoted"
(cd "$work/revision-promoted-src" && go build -o "$work/promoted" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/revision-promotion" \
  --baseline "$work/baseline" --candidate "$work/promoted" \
  --candidate-revision "$promoted" --family revision "$work/revision-tagged" \
  --cases test/typo-eval/reviews/revision.cases.json
diff -r "$work/revision-promotion/candidate" "$work/revision-promotion/revision"
python3 test/typo-eval/remaining.py "$work/promoted" "$work/snapshot" \
  "$work/revision-controls" >"$work/revision-fields.tsv"
(cd "$work/revision-promoted-src" && make test)
```
