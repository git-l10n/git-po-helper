# Field annotations for offline replay

Pass a JSON array to `replay.py --cases FILE`. Each object identifies
one labeled field and expected error type. For example, this annotation
checks an injected mutation of a French translation in the frozen corpus.

```json
[{
  "id": "fr-am-diff-mutant",
  "catalog": "reference",
  "locale": "fr",
  "msgid": "Use 'git am --show-current-patch=diff' to see the failed patch",
  "plural_index": 0,
  "rule": "option",
  "field": "git am/--show-current-patch/value/1",
  "error_type": "changed-value",
  "field_literal": "wrong",
  "truth": "error",
  "rationale": "The option requires the literal value diff.",
  "replacement": "Utilisez 'git am --show-current-patch=wrong' pour visualiser la rustine en échec",
  "target_diagnostics": ["mismatched patterns: --show-current-patch=diff, --show-current-patch=wrong"]
}]
```

Supply `msgctxt` and `msgid_plural` exactly when present. Omit
`replacement` to check the original translation. Use `valid` for a
legitimate target field or `uncertain` for an unresolved annotation.
Register exact, human-reviewed message bodies as target signatures and
list independent known warnings in `other_diagnostics`. Unknown messages,
ambiguous legacy plural diagnostics and repeated target text require
review. Raw logs and isolated catalogs are retained under `cases/ID/`.
An unlabeled catalog contributes only raw and classified replay output.

## Replaying text reports

Tell `replay.py` which default text layout each binary produces.
Use `--report-format RUNNER=FORMAT` once per baseline, candidate or
named family runner. These options apply to both whole catalogs and
isolated cases. They belong to the replay tool. Leave `check-po` in
its default text mode.

| Format | Required evidence | Accepted exits |
| --- | --- | --- |
| `legacy` | Historical msgfmt header and excerpts, failure trailer for violations | 0, 255 |
| `classic` (default) | msgfmt counts and complete diagnostic blocks, failure trailer for violations | 0, 1 |
| `result` | Transitional msgfmt counts and one final Result | 0, 1 |
| `summary` | Translation statistics table and one final Result, with Summary when applicable | 0, 1 |

`--legacy-exit-code RUNNER` is shorthand for the legacy format.
Do not specify both for the same runner. A truncated `result` report
can resemble a successful `classic` report. The tool rejects missing
completion evidence, inconsistent exits and incomplete checks instead
of retrying another format.

To compare the pinned exit-255 baseline with a clean current build,
use the [reproduction recipe](reviews/remaining-results.md#reproduce)
through creation of `$work/cases.json`. From the helper repository,
in the same shell, run the following commands. Use a fresh output
directory on each run to preserve previous results.

```sh
go build -o "$work/current" .
python3 -B test/typo-eval/replay.py "$work/snapshot" "$work/current-results" \
  --baseline "$work/baseline" --candidate "$work/current" \
  --candidate-revision "$(git rev-parse HEAD)" \
  --report-format baseline=legacy --report-format candidate=summary \
  --cases "$work/cases.json"
jq '.labeled | {totals, attribution_count}' "$work/current-results/report.json"
```

For ordinary entries, equivalent diagnostics give the same score across
layouts. For plurals, only a verified `msgstr[n]` matching the target
index can establish a hit. If two forms have identical translations,
an unindexed diagnostic remains `pending`. A verified finding for form
1 can identify an error in that form and leave valid form 0 clear.
Missing, contradictory or out-of-range indices cannot resolve a finding.

Each runner excludes pending cases from its denominator. Transitions
require two scored outcomes. When matching diagnostic evidence gains
reliable form indices, each case lists resolved outcomes separately
under `attribution_changes`. The total in `labeled.attribution_count`
distinguishes these changes from rule improvements.
