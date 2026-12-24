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

Select each binary's expected text layout before running the replay.
For example, add `--report-format baseline=classic --report-format
candidate=summary` to compare the default msgfmt layout with the
translation table and final result. Use `result` for intermediate builds
that print both msgfmt statistics and a final result. Use `legacy` for
historical exit 255 builds (equivalent to `--legacy-exit-code RUNNER`).
Named family runners accept the same options. Reports never fall back
to another layout if completion evidence is missing.

For indexed plurals the scorer checks each excerpt against its form.
Only the nominated index can hit the target. Each case records changes
from ambiguous to verified attribution under `attribution_changes`,
separately from scored transitions. The total is `attribution_count`.
