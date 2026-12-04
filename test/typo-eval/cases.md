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
