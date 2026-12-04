# Git command names and worktree actions

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The default checker now verifies Git command names and worktree actions.
On the 22 tracked catalogs it found 18 incorrect command names, including
three Bulgarian usage lines whose checks had previously passed. The frozen
Bulgarian reference file contains the same three errors. Promotion followed
a second review of the historical diagnostic overlaps described below.

## Labeled fields

The [15 annotations](command-path.cases.json) cover the command name in
`git am --quit`, the action in `git worktree add`, and three Bulgarian
usage lines from the template. Each controlled mutation changes a single
command word. The original examples retain their localized punctuation,
line breaks and argument placeholders.

| Source | Locale | Fields per locale | Baseline | Previous default | Candidate |
| --- | --- | ---: | --- | --- | --- |
| Original advice | bg, fr, zh_CN | 2 | 2 TN | 2 TN | 2 TN |
| Mutated advice | bg, fr, zh_CN | 2 | 2 FN | 2 FN | 2 TP |
| Original erroneous usage lines | bg | 3 | 3 FN | 3 FN | 3 TP |

Nine FN became TP, six TN stayed TN, and all other transitions were zero.
The catalog differences below are reported separately from the field counts.

## Full catalog differences

| Input | Locale | Added | Adjudication of each changed command name |
| --- | --- | ---: | --- |
| Fixed | bg | 3 | `pull` became `push`, `refs` became `ref`, and `stash import` became `bisect import`. |
| Fixed | es, sv | 1 each | The example explains `switch`; both translations use `checkout`. |
| Fixed | ga | 6 | The quoted `add` is missing. `checkout` became `check` and `pull` became `tarraing`. Two submodule usage lines put `achoimre` or `sioncrónú` in place of `submodule`. The conflict advice translates `revert --continue` as `ar ais --continue ar aghaidh`. |
| Fixed | id | 1 | The `reflog [show]` usage line starts with `remote [show]`. |
| Fixed | tr | 2 | `notes merge` became `remove merge`, and the mirroring advice changes `push` to `pull`. |
| Fixed | uk | 3 | `refs` became `ref`, `submodule summary` became `summary submodule`, and the usage line translates `version` as `версія`. |
| Fixed | vi | 1 | The conflict advice uses `rebase --skip` in place of `revert --skip`. |
| Fixed | af, ca, de, el, fr, is, it, ko, pl, pt_BR, pt_PT, ru, zh_CN, zh_TW | 0 | Identical diagnostics for each locale. |
| Reference | bg | 3 | Same three incorrect usage lines as in the fixed file. |
| Reference | fr, zh_CN | 0 | Identical diagnostics for both locales. |

All additions above were confirmed against the source and translation.
There were zero removed or changed findings. With `--report-typos=error`,
both Bulgarian catalogs now exit 255 and include the final failure message.
Other checks and all remaining exit codes agree with the previous default.
Comparison to the pinned baseline additionally includes the three
[configuration command fixes](config-command.md) in ga and pt_PT.
See the [frozen catalog inventory](inline-config.md#unlabeled-catalog-comparison)
for coverage by locale.

Qualification used the revised parser after the initial candidate
misidentified prose about a Git repository, mispaired a Swedish quoted
command, and reported a missing name in a line-wrapped Korean command.
The corrected candidate passed these original translations.

## Historical integration fixtures

A trial registration in the default checker produced nine additional
`field overlap needs review` diagnostics in the `po-2.31.1` fixtures:
seven in pt_PT, one in bg and one in sv. For example, where Portuguese
replaces `git cherry-pick --skip` with `git am --skip`, the candidate
reports the command change while the legacy check also reports the
missing `git cherry-pick` token. In another entry `--skip` itself is
also missing. The original trial reported both command findings. The Swedish fixture flags a normalized `--format=<...>...`
token during the comparison of command names. These additional records
are outside the frozen field counts. A second tagged replay resolved all nine overlaps. Eight legacy tokens
covered the paired `git` prefix and the changed command name exactly:

| Fixture | Command substitutions | Independent legacy findings retained |
| --- | --- | --- |
| pt_PT | `revert → cherry-pick`, `rev-list → status`, `cherry-pick → am`, `cherry-pick → reset`, `range-diff → merge`, `range-diff → mv`, `submodule → submodule--helper` | `--abort`, `s--abort`, `--not`, `--remotes`, `--skip`, `update_clone` |
| bg | `revert → cherry-pick` | The paired command accounts for the entire legacy token. |
| sv | Both commands are `git verify-tag`. | The malformed `--format=<format]` keeps its legacy diagnostic. |

Comparing the two tagged binaries on these three historical catalogs
showed no further changes. The Traditional Chinese standalone control
reported `add → ajouter` inside `git worktree add --orphan` (exit 255)
and accepted the valid command (exit 0).

The untagged build produces the same diagnostics and exit codes as the
reviewed candidate on all 25 catalogs. Of the 36 previously missed fields
in the [historical ledger](combined.tsv), it detects the six command-word
mutations and the three erroneous Bulgarian originals. The remaining 27
belong to other rule families. The standalone Traditional Chinese action
control also passes in the untagged build.

## Reproduction

Prepare the pinned baseline and frozen snapshot with the
[inline assignment instructions](inline-config.md#reproduction).
Build the reviewed candidate at the revision immediately before promotion,
and the default checker at the promotion commit.

```sh
reviewed=989cbac27c7dde181a576dedc91a6c8bcfff4010
promoted=$(git log -1 --format=%H --diff-filter=D -- util/check-po-command-path-candidate.go)
git worktree add --detach "$work/command-src" "$reviewed"
git worktree add --detach "$work/promotion-src" "$promoted"
(cd "$work/command-src" && go build -tags typo_command_path -o "$work/command-path" .)
(cd "$work/promotion-src" && go build -o "$work/command-default" .)
python3 test/typo-eval/replay.py "$work/snapshot" "$work/command-results" \
  --baseline "$work/baseline" --candidate "$work/command-default" \
  --candidate-revision "$promoted" --family command_path "$work/command-path" \
  --cases test/typo-eval/reviews/command-path.cases.json
diff -r "$work/command-results/candidate" "$work/command-results/command_path"
python3 test/typo-eval/remaining.py "$work/command-default" "$work/snapshot" \
  "$work/command-controls" >"$work/command-fields.tsv"
(cd "$work/promotion-src" && make test)
```

The initial comparison of 25 catalogs took 9.80 s for the baseline,
11.26 s for the previous default and 11.25 s for the tagged candidate.
The environment used Go 1.27.4 (darwin/amd64), Git 2.56.1.743.g86e79b2795
and msgfmt 1.0.
