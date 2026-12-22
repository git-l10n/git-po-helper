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

## Real catalogs

Set REPO to a clean Git v2.56.0 checkout at
`a018953688f1b10bddf91bff8747068f5f4746a4` and OUT to a new directory.
Keep the same tools on PATH for generation and freezing. From the helper root run

```sh
make -C "$REPO" po/git.pot
python3 test/format-eval/freeze.py "$REPO" "$REPO/po/git.pot" "$OUT"
python3 -B test/format-eval/test_freeze.py
```

The manifest records tool versions at freeze time and hashes both the
supplied original.pot and po/git.pot with a fixed header creation date.
Compare normalized hashes across builds. Identical inputs and tool
versions reproduce the same manifest regardless of output location.
The 22 PO files come from committed blobs. Keep snapshots outside Git.

## Calibrate generic and trusted checks

Run from the helper root with OUT set to the absolute snapshot directory.
The first test uses a built-in pair. The second uses Python 3 to verify
the snapshot with replay.verify and checks the verified bytes.

```sh
unset FORMAT_SNAPSHOT
go test ./util -run '^TestFormatCalibration$' -count=1 -v
FORMAT_SNAPSHOT="$OUT" go test ./util -run '^TestFormatCalibration$' -count=1 -v >calibration.log &&
    sed -n 's/.*calibration=//p' calibration.log >calibration.json
```

Check the manifest SHA-256 and case count before comparing runs.
Each case is a PO file. The entry count includes headers and obsolete
entries. IDs hash the full finding key shown beside each result. Use
score.py with a matching --target inventory. Comparing two runs checks
repeatability only. The adapter omits native PO diagnostics.

The built-in pair yielded one case with six entries. Two separate
frozen copies yielded identical JSON for 22 cases and 124342 entries.
An empty directory, an unreadable manifest and a modified fr.po each
failed the explicit run without emitting a calibration record.

## Compare two helpers

Set BIN to the absolute directory of the gettext release to test.

```sh
PATH="$BIN:$PATH" python3 -B test/format-eval/replay.py "$BASE" "$CANDIDATE" "$OUT" >report.json
python3 -B -m unittest discover -s test/format-eval
```

Replay keeps the first msgfmt directory and /usr/bin and /bin on PATH.
Each invocation gets a separate copy of the verified inputs. Inspect
runs.default and runs.git for exit codes, raw streams and equality after
temporary path replacement. Replay exits 0 for completed comparisons,
including differences and check violations (helper exit 1). Exit 2
indicates a snapshot or execution error. Check stderr for setup failures
and the JSON report for errors from individual helper invocations.

## Score labelled runs

Run `python3 test/format-eval/score.py observed.json` with the same
cases, paths and findings structure as targets.json. Use one case per
invocation. Supply an optional case tmp_root to strip a temporary directory
prefix from its path. Include one finding per top-level display, keeping
native details nested. Mark uncertain matches with `"ambiguous": true`
for separate review. Omit disabled warnings from the expected findings
in a separate `--target FILE`, retaining all required blockers.

Errors and failures match by case, path, ID and severity. Repeated
displays of the same identity count as duplicates even across severities.
Warning hits, misses and extras count unique identities. Extra warning
identities are listed for review. A null rate means no denominator.
Real catalog comparisons lack labels and remain unscored.

## Format capability evidence

Run in this directory with BIN set to each GNU gettext bin directory.

```sh
mixed=$(mktemp)
awk '{print} /^#, c-format$/ {print "#= fuzzy"}' invalid/fr.po >"$mixed"
for po in valid/fr.po invalid/fr.po legacy/fr.po "$mixed"; do
    LC_ALL=C PATH="$BIN:/usr/bin" msgfmt --check --statistics -o /dev/null "$po"
    echo "$po $?"
done
rm "$mixed"
```

| Measured releases | valid | invalid | legacy | mixed |
| --- | --- | --- | --- | --- |
| 0.14.4 | 0 | 1 (16) | 0 | 1 (17) |
| 0.15, 0.16, 0.17, 0.18, 0.19, 0.21, 0.22, 0.23 | 0 | 1 (17) | 0 | 1 (18) |
| 0.26, 1.0 | 0 | 1 (17) | 1 (17) | 0 (fuzzy) |

Each exit 1 reported “format specifications in 'msgid' and 'msgstr' for
argument 1 are not the same” at the indicated line. All runs completed.
Other versions and rules remain untested in this matrix.

### Header evidence

From this directory, select each measured msgfmt on PATH and run the
following with Python 3. All eleven points in formatMatrix returned
1, 0, 1, 1, 0, 0 for duplicate-entry, duplicate-field, invalid-utf8,
invalid-ascii, latin1 and an octal escape, respectively. With invalid
bytes, a lowercase field name returned 1 and an earlier Latin-1
declaration returned 0 on all eleven versions.

```python
import os, subprocess
from pathlib import Path

data = Path("valid/fr.po").read_bytes()
field = next(x for x in data.splitlines(True) if x.startswith(b'"Content-Type:'))
cases = [data.split(b"\n\n")[0] + b"\n\n" + data, data.replace(field, field * 2)]
for encoding in (b"UTF-8", b"ASCII", b"ISO-8859-1"):
    cases.append(data.replace(b"UTF-8", encoding).replace(b"Fichier", b"\xe9"))
cases.append(data.replace(b"Fichier", br"\351"))
bad = data.replace(b"Fichier", b"\xe9")
cases.append(bad.replace(b"Content-Type:", b"content-type:"))
cases.append(bad.replace(b"Content-Type:", br"X-Previous: charset=ISO-8859-1\nContent-Type:"))
for case in cases:
    print(subprocess.run(["msgfmt", "--check", "-o", os.devnull, "-"],
                         input=case, env=dict(os.environ, LC_ALL="C")).returncode)
```

## Git v2.56.0 calibration before enabling trusted checks

Use the [frozen manifest](manifest-v2.56.0.json) and the Real catalogs
recipe above. Set BASE to the 0cd118f binary, CANDIDATE to an absolute
output path and BIN to the gettext 1.0 bin directory. Run at the helper
revision introducing this manifest. Repeat the Go test at 0c79f7e for
the pre-fix record. Use the same OUT for both.

```sh
go build -o "$CANDIDATE" .
FORMAT_SNAPSHOT="$OUT" go test ./util -run '^TestFormatCalibration$' -count=1 -v >calibration.log &&
    sed -n 's/.*calibration=//p' calibration.log >calibration.json
grep -E 'RUN |manifest=|PASS:' calibration.log
shasum -a 256 "$OUT/manifest.json" calibration.json
PATH="$BIN:$PATH" python3 -B test/format-eval/replay.py "$BASE" "$CANDIDATE" "$OUT" >report.json
```

TestFormatCalibration passed with 22 cases and 124342 entries.
The manifest and corrected record had these respective SHA-256 values.
A new POT timestamp changes both hashes. Compare the normalized POT
and PO inputs, then the cases object across such builds.

```text
131b2f571c2c5d3e5f664a71acebaa90d6ed78eddd7df41f52dc2f375548572a
b2d14e59a8e5638b26b773ab42ed3afb60c3fa394ee2d68d403da4edda5c9b6a
```

Both CLI policies matched baseline exit 1 and both normalized streams
exactly, including existing completeness failures. No migration changes
appeared. The adapter adds the following Git policy errors. Each PO
declaration was checked against its matching POT entry. Numbers are first
lines, and stage prompts follow mode, deletion, addition, hunk order
where present. A missing C and extra Perl flag count separately.

| Message | PO lines | Difference from POT |
| --- | --- | --- |
| Apply? | el 7791, ko 5672 | missing c-format |
| could not find author | vi 5910 | missing c-format |
| HEAD up to date, ordinary and forced | el 15885/15895, ko 16332/16342 | extra sh-format |
| .gitmodules in working tree | el 18051, it 22405 | extra sh-format |
| bisect run success | es 2532, pl 11382, pt_PT 11546 | extra c-format |
| Stage mode/deletion/hunk | el 20938/20943/20948, ko 17432/17437/17442 | missing c-format and extra perl-format |
| Stage all four prompts | es 175/179/183/187, it 242/247/252/257 | extra perl-format |
| Stage all four prompts | pl 288/293/298/303, pt_PT 461/466/471/476 | extra perl-format |

The 40 distinct errors across 34 entries match the independent flag
inventory over 106140 matched entries. Older PO references still cite
Perl and shell implementations. The current template requires C alone
for staging. Even untranslated entries must preserve declarations.

Only bg.po changed between adapter runs. Its repeated Plural-Forms
label at line 312 caused one false blocker (invalid nplurals) and two
unexpected missing-argument warnings at 16414 and 16423. Form zero
is singular only, so both bundle messages correctly omit the count.
All eleven releases listed above accepted 6322 translations and rejected
a three-form control with nplurals = 3. Repeat for each BIN.

```sh
control=$(mktemp)
sed '312s/nplurals=2/nplurals=3/' "$OUT/po/bg.po" >"$control"
for po in "$OUT/po/bg.po" "$control"; do
    LC_ALL=C PATH="$BIN:/usr/bin" msgfmt --check --statistics -o /dev/null "$po"
    echo "$po $?"
done
rm "$control"
```

After correction there were no unexplained blockers, missing inventory
items or repeated identities. Expected, observed, missing, extra and
duplicate warnings were all zero. These are reviewed differences on
unlabelled catalogs. Overall false positive and miss rates remain unknown.

See the [cross-version report](matrix.md) for results after activation.
