# Test fixtures

## `ga-zero-width.po`

Three entries from `po/ga.po` at git-l10n/git-po commit
`be38539fbd77a80afb21fa2096ac8d85c762a077` contain pairs of U+200B
after an ordinary space on lines 18198, 22725 and 24886. The fixture
spells each U+200B as `\342\200\213`. `TestIrishZeroWidthSpaces` checks
both this spelling and the original UTF-8 bytes.

## `zh_CN_example.po`

A trimmed PO file containing the **header** (comments + metadata) and the
**first sevel content entries** from `po/zh_CN.po` (e.g. from the
git-l10n/git-po repository). Used by **t0120-msg-select-json-roundtrip.sh**
to verify PO ↔ gettext JSON round-trip: after converting to JSON and back
to PO, both files are formatted with `msgcat` and compared; they must be
identical.

To regenerate this fixture from a full `zh_CN.po` (e.g. `../git-po/po/zh_CN.po`):

```sh
git-po-helper msg-select --range "1-20" -o test/fixtures/zh_CN_example.po /path/to/po/zh_CN.po
```
