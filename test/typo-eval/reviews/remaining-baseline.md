# Remaining field-level misses before rule changes

This historical review uses the corpus, annotations and replay scripts from
helper commit `b26b367`. Run its reproduction commands from that checkout.
See the [Git v2.56.0 replay](remaining-results.md) for the current baseline.

The untagged checker at `d44a64021a457196c784b2cee07e62751f8cf75f`
still missed all 36 fields scored FN in the default column of the
[combined evaluation](combined.md). The [replayed ledger](remaining-baseline.tsv)
retains the historical ID, rule family, locale, catalog, target field, expected
error, input type and both outcomes. Twelve are original translation errors
and 24 are controlled edits. The family annotations alongside the ledger
identify each entry and its expected diagnostics.

Three additional isolated zh_TW examples exercised the default CLI independently.
The valid and edited translations differ only at the target shown below.

| Source fragment | Edited literal | Valid translation | Edited translation |
| --- | --- | --- | --- |
| `git worktree add --orphan` | `ajouter` for `add` | TN, exit 0 | FN, exit 0 |
| `git cat-file -e` | `-z` for `-e` | TN, exit 0 | FN, exit 0 |
| `HEAD^{tree}` | `arbre` for `tree` | TN, exit 0 | FN, exit 0 |

## Reproduction

Prepare the [pinned catalog snapshot](combined.md#reproduce) and set `snapshot` to its
absolute path. From the helper repository root, run:

```sh
work=$(mktemp -d)
mkdir "$work/src"
git archive d44a64021a457196c784b2cee07e62751f8cf75f | tar -x -C "$work/src"
(cd "$work/src" && go build -o "$work/checker" .)
python3 -B test/typo-eval/remaining.py "$work/checker" "$snapshot" "$work/run" > "$work/fields.tsv"
diff -u test/typo-eval/reviews/remaining-baseline.tsv "$work/fields.tsv"
cat "$work/run/controls.json"
```

The replay writes the PO and raw CLI output for each field under
`run/cases/<id>/` and for each control under `run/zh_TW-<case>-<variant>/`.
Each control runs `check-po --pot-file=no --no-check-filter --report-typos=error`
against one isolated PO entry. All six control logs had an empty pattern section.
