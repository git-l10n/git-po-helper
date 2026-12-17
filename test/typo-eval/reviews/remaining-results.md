# Default literal checks after the six rule promotions

The untagged checker at `c995c1a56574df41bbbc223febb19e0d000f472b`
detects all 36 misses frozen at `d44a64021a457196c784b2cee07e62751f8cf75f`.
The [field ledger](remaining-results.tsv) records both outcomes and the
diagnostics emitted for the 229 fields available in the release corpus. Use the ID to look
up the original PO entry, edit, expected field and permitted diagnostics
in the corresponding family’s `.cases.json`.

## Corpus baseline

Git tag **v2.56.0** resolves to commit
`a018953688f1b10bddf91bff8747068f5f4746a4`. The 22 PO files and
`command-list.txt` come from that commit. Its generated `po/git.pot`
contains 6,471 non-header entries. The reference copies of Bulgarian,
French and Simplified Chinese match the tracked files byte for byte.

| Reference file | SHA-256 |
| --- | --- |
| `po/git.pot` | `2b05a733a92b1dc8ee07b10975fe09693fe9b502eac2881388636811b9d650e8` |
| `po/bg.po` | `f4d869358a755d2e13eb5236c231aaf1e296573da9e4f9d27366e7562116dd23` |
| `po/fr.po` | `18169e0f6fc8fc7ee6b351b6f9fa60408c8c3978316b0f2a6be870d2ba54de4c` |
| `po/zh_CN.po` | `2fc5066f3257a2d4ea044563565dd178ff2c280b6a66b4b1d59e7a7165386dbf` |

Four Bulgarian annotations for `checkout.defaultRemote` and
`remote.%s.followRemoteHEAD` use the release wording and apply each
mutation to that translation. The release Bulgarian catalog has no
`--drop-filtered` entry. Its two historical `bg-filter-blob-limit` cases
are therefore excluded from the release score. The Bulgarian metavar
remains covered by the checker's regression tests. The historical 231-field
ledger and annotations are available at helper commit `b26b367`.

## Field transitions

| Input | FN → TP | TP → TP | TN → TN | Pending → pending |
| --- | ---: | ---: | ---: | ---: |
| Original translations | 12 | 21 | 98 | 3 |
| Controlled edits | 24 | 65 | 3 | 3 |
| Total | 36 | 86 | 101 | 6 |

The 223 scored fields yield 122 TP, 0 FP, 0 FN and 101 TN. The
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
diagnostics. Syntax and completeness output matched. Both checker versions returned 0 for Afrikaans and 255 for the other
24 inputs. Both Bulgarian runs already failed template completeness checks.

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
as `請使用 --value=<pattern>，再重試`, raised a legacy pattern mismatch
with the checker evaluated here. The subsequent [synopsis and punctuation checks](../../../docs/check-po-typos.md#default-checks)
cover this case and the Swedish range separator found outside this cohort.

## Reproduce

From the helper repository, set `git_po` to the absolute path of the Git
checkout at v2.56.0. Use the same gettext toolchain for regeneration
(GNU gettext 1.0). The freeze step pins the creation date in its copy of
the POT header and verifies all other bytes against the digest above.
Helper commits identify the checker binaries independently of the Git
release used as input.

```sh
work=$(mktemp -d)
test "$(git -C "$git_po" rev-parse HEAD)" = a018953688f1b10bddf91bff8747068f5f4746a4 || exit 1
make -C "$git_po" po/git.pot
python3 -B test/typo-eval/freeze.py "$git_po" "$git_po/po" "$work/snapshot"
baseline=dcf8e7aa87f75b22179fce333bdfb1b16a979a79
previous=d44a64021a457196c784b2cee07e62751f8cf75f
current=c995c1a56574df41bbbc223febb19e0d000f472b
git worktree add --detach "$work/baseline-src" "$baseline"
(cd "$work/baseline-src" && go build -o "$work/baseline" .)
git worktree add --detach "$work/previous-src" "$previous"
git worktree add --detach "$work/final-src" "$current"
(cd "$work/previous-src" && go build -o "$work/previous" .)
(cd "$work/final-src" && go build -o "$work/final" .)
jq -s add test/typo-eval/reviews/*.cases.json >"$work/cases.json"
python3 -B test/typo-eval/replay.py "$work/snapshot" "$work/final-results" \
  --baseline "$work/baseline" --candidate "$work/final" \
  --candidate-revision "$current" --family previous "$work/previous" \
  --legacy-exit-code baseline --legacy-exit-code candidate \
  --legacy-exit-code previous \
  --cases "$work/cases.json"
python3 -B test/typo-eval/remaining.py --legacy-exit-code "$work/final" "$work/snapshot" \
  "$work/controls" >"$work/recovered.tsv"
cat "$work/controls/controls.json"
(cd "$work/final-src" && make test)
```

The replay writes per-case input and CLI logs under `final-results/cases/`
and raw catalog logs under `final-results/{previous,candidate}/`.
`final-results/report.json` contains both sides’ field outcomes,
diagnostics, pending reasons, catalog sections and exit codes.

All three binaries above predate the CLI exit status change. The replay
tools accept 255 only for explicitly selected runners with corroborating
findings. They record the raw status and `legacy_exit_code` in catalog
and field results, including `controls/fields.json` and
`controls/controls.json`. The flags apply only to the Python tools.

To compare the historical baseline with a current clean checkout using
the same snapshot and cases, select only the baseline for legacy checks.

```sh
go build -o "$work/candidate" .
python3 -B test/typo-eval/replay.py "$work/snapshot" "$work/mixed" \
  --baseline "$work/baseline" --candidate "$work/candidate" \
  --candidate-revision "$(git rev-parse HEAD)" --legacy-exit-code baseline \
  --cases "$work/cases.json"
python3 -B test/typo-eval/remaining.py "$work/candidate" "$work/snapshot" \
  "$work/current-controls" >"$work/current.tsv"
```
