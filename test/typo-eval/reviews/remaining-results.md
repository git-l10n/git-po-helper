# Default literal checks after the six rule promotions

The untagged checker at `c995c1a56574df41bbbc223febb19e0d000f472b`
detects all 36 misses frozen at `d44a64021a457196c784b2cee07e62751f8cf75f`.
The [field ledger](remaining-results.tsv) records both outcomes and the
diagnostics emitted for each of the original 231 IDs. Use the ID to look
up the original PO entry, edit, expected field and permitted diagnostics
in the corresponding family’s `.cases.json`.

## Field transitions

| Input | FN → TP | TP → TP | TN → TN | Pending → pending |
| --- | ---: | ---: | ---: | ---: |
| Original translations | 12 | 21 | 99 | 3 |
| Controlled edits | 24 | 66 | 3 | 3 |
| Total | 36 | 87 | 102 | 6 |

The 225 scored fields now yield 123 TP, 0 FP, 0 FN and 102 TN. The
[baseline ledger](remaining-baseline.tsv) identifies the 36 target fields.
All six pending fields retain their original annotation and stay outside
both score denominators.

| Promoted rule | Original misses recovered | Edited misses recovered |
| --- | ---: | ---: |
| [Command paths and actions](command-path.md) | 3 | 6 |
| [Short options and separators](short-option.md) | 6 | 6 |
| [Refs and revisions](revision.md) | 2 | 3 |
| [Dynamic configuration keys](dynamic-config.md) | 1 | 3 |
| [Refspecs](refspec.md) | 0 | 3 |
| [Function calls](function.md) | 0 | 3 |

Three Bulgarian descriptions retain the function name without call syntax.
Their annotations leave open whether parentheses are required in prose.
The default emits no warning for those fields. Three qualified-ref edits
(bg, fr, zh_CN) now emit the missing-colon diagnostic alongside the
legacy `refs/heads/` mismatch. Ownership of the latter remains ambiguous.
The ledger records both messages for each edit. The independent
[format-atom candidate](format-atom.md) still has overlapping diagnostics
in two Bulgarian edits. Its specialized check remains offline.

## Whole catalogs

The replay used the pinned 22-language corpus and three separately
hashed reference catalogs. Counts below are newly diagnosed fields per
catalog, so the two Bulgarian inputs count separately. In the Spanish
catalog, two older generic warnings also changed to single field-specific
diagnostics. Syntax and completeness output matched. The two Bulgarian
inputs gained the final command-failure line as their exits changed from
0 to 255. The
other 23 inputs returned 255 with each checker.

| Catalog | Added fields | Adjudication |
| --- | ---: | --- |
| Fixed bg and reference bg | 3 each | `pull` became `push`, `refs` became `ref`, and `stash` became `bisect`. |
| Fixed es | 1 | `switch` became `checkout`. Two additional replacements identify the misspelled `prefetch` and `remotes` namespaces. |
| Fixed ga | 8 | Six changed or missing command words, one missing separator and one missing revision peel. |
| Fixed id | 6 | Changed `reflog` command, two deletion flags made optional, changed `[-Z]` case, joined separator and changed optional separator. |
| Fixed ko | 1 | Missing parent operator. |
| Fixed sv | 1 | `switch` became `checkout`. |
| Fixed tr | 2 | Changed `notes` and `push` commands. |
| Fixed uk | 4 | Three changed command words and one missing optional separator. |
| Fixed vi | 2 | Changed `branch` configuration section and `revert` command. |
| Remaining 13 fixed catalogs and reference fr, zh_CN | 0 | Identical pattern diagnostics. |

These 31 additions and two replacements explain the catalog differences.
All added warnings correspond to errors in these examples. The Indonesian
`git hook run` continuation preserves `[-- <argumen kait>]`. Review found
an intermediate false alarm there; the final checker accepts the translation
and reports a genuinely removed separator in the regression test. Unknown
misses in unannotated entries cannot be estimated from these counts.

## CLI controls and remaining limitation

Each isolated zh_TW translation preserved its literal and exited 0 in
`error` mode. Changing only `add` to `ajouter`, `-e` to `-z`, or
`^{tree}` to `^{arbre}` gave exit 255 with exactly one diagnostic naming
the changed field. The baseline accepted all three edits. The integration
test in `test/t0031-check-typos-in-po.sh` runs both `check-po` and
`check-commits` with a changed `checkout.defaultRemote=origin` value.
Both skip the diagnostic in `none`, warn and succeed in `warn`, and
diagnose the value and fail in `error`. The full suite passed, including
291 integration tests.

A separate zh_TW example, `Use --value=<pattern>, then retry` translated
as `請使用 --value=<pattern>，再重試`, still raises a legacy pattern mismatch.
The generic matcher includes the ASCII prose comma in its token. This
known false alarm is outside the labeled cohort and its score.

## Reproduce

From the helper repository, prepare the empty absolute work directory,
pinned baseline binary and frozen snapshot as in the
[historical replay](combined.md#reproduce). Build both untagged checkers
from their recorded revisions. The `previous` column is the default
immediately preceding this work. The `baseline` run retains the older
pinned checker for comparison with the original evaluation.

```sh
previous=d44a64021a457196c784b2cee07e62751f8cf75f
current=c995c1a56574df41bbbc223febb19e0d000f472b
git worktree add --detach "$work/previous-src" "$previous"
git worktree add --detach "$work/final-src" "$current"
(cd "$work/previous-src" && go build -o "$work/previous" .)
(cd "$work/final-src" && go build -o "$work/final" .)
jq -s add test/typo-eval/reviews/*.cases.json >"$work/cases.json"
python3 -B test/typo-eval/replay.py "$work/snapshot" "$work/final-results" \
  --baseline "$work/baseline" --candidate "$work/final" \
  --candidate-revision "$current" --family previous "$work/previous" \
  --cases "$work/cases.json"
python3 -B test/typo-eval/remaining.py "$work/final" "$work/snapshot" \
  "$work/controls" >"$work/recovered.tsv"
cat "$work/controls/controls.json"
(cd "$work/final-src" && make test)
```

The replay writes per-case input and CLI logs under `final-results/cases/`
and raw catalog logs under `final-results/{previous,candidate}/`.
`final-results/report.json` contains both sides’ field outcomes,
diagnostics, pending reasons, catalog sections and exit codes.
