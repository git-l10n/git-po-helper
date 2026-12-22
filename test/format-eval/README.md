# Offline format fixtures

Run `python3 test/format-eval/test_labels.py` from the repository root.
The synthetic results check targets independently of any candidate binary.
Each finding is scoped to its case and path. Numbers in IDs are PO lines.
Native keys reference baseline.json details with the tool path removed.
The missing case hides gettext. No check writes files, so update hashes
are null. The minimum is the target default. demo.pot pairs with valid/fr.po.

To reproduce baseline.json, build BASE from 0cd118f and set BIN to the
GNU gettext 0.21 bin directory. Use absolute paths and run here.

```sh
check() { LC_ALL=C "$BASE" check-po --policy=generic --no-check-filter --pot-file=no "$1"; }
for po in */fr.po; do PATH="$BIN:/usr/bin" check "$po"; echo "$po $?"; done
PATH=/usr/bin check valid/fr.po; echo "missing $?"
```

On macOS with no system gettext the missing run returned 2. The legacy
case passed 0.21 with `#=`, but GNU msgfmt 1.0 rejected argument 1 with
`msgfmt -o /dev/null --check --statistics legacy/fr.po` (exit 1).
