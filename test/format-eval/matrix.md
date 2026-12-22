# GNU gettext comparison after activation

Compared 0cd118f with a38a2ed on macOS. Each column below represents
every listed release independently. The two newer releases recognize
`#=`. Other releases were unavailable and remain untested.

* A covers 0.14.4.
* B covers 0.15, 0.16, 0.17, 0.18, 0.19, 0.21, 0.22 and 0.23.
* C covers 0.26 and 1.0.

## Labelled cases

Cells show native exit / baseline exit / enabled exit. Parentheses give
the native argument error line. The baseline matched both disabled forms
in combined output and exit status. The candidate default matched
`--no-go-format-check=false` on both measures.

| Case | A | B | C | Enabled top-level result |
| --- | --- | --- | --- | --- |
| valid | 0/0/0 | 0/0/0 | 0/0/0 | none |
| invalid | 1/1/1 (16) | 1/1/1 (17) | 1/1/1 (17) | argument 1, Go and native |
| legacy | 0/0/1 | 0/0/1 | 1/1/1 (17) | argument 1, Go plus native in C |
| missing | absent/2/2 | absent/2/2 | absent/2/2 | gettext is not installed |
| warning | 0/0/0 | 0/0/0 | 0/0/0 | unsupported %Q in msgid |
| trusted | 1/1/1 (16) | 1/1/1 (17) | 1/1/1 (17) | argument 1, Go, Git POT and native |
| empty | 0/0/0 | 0/0/0 | 0/0/0 | none |
| gap (two files) | 0/0/0 | 0/0/0 | 0/0/0 | one unverified 0.24 warning |

Native rejections reported “format specifications in 'msgid' and 'msgstr'
for argument 1 are not the same” and one fatal error. Group A omitted
translation statistics on rejection. Each enabled mismatch kept the
original native line as a detail when rejected locally. All groups showed
the same Go error or warning at entry start 15. Map the argument error
(expected %s, actual %d) to translation line 17 and the warning to source
line 16 for [target IDs](targets.json). Tool failure counts as a blocker.
Exclude statistics, fatal summaries and command status from findings.

| Per release | Unexpected / actual blockers | Missed / required | Duplicate / confirmed displays | Warnings hit / missing / extra / repeated |
| --- | --- | --- | --- | --- |
| Enabled A, B, C | 0/4 | 0/4 | 0/6 | 2/0/0/0 |
| Baseline or disabled A, B | 0/3 | 1/4 (legacy) | 0/3 | 0/0/0/0 |
| Baseline or disabled C | 0/4 | 0/4 | 0/4 | 0/0/0/0 |

No ambiguous or unexpected warning identities remained. Each row uses
eight invocations. Count missing once per suite even though PATH hides
gettext in every group. Grouping under the same release never combines
enabled and disabled counts.

## Reproduce

Use the [build and snapshot instructions](README.md) with absolute BASE,
CANDIDATE and BIN. Start in test/format-eval with a fresh scratch directory
outside Git, no user configuration, and no system msgfmt.

```sh
work=$(mktemp -d)
cp -R valid invalid legacy warning "$work/"
mkdir "$work/empty" "$work/gap"
sed 's/demo 1/Git 1/' invalid/fr.po >"$work/fr.po"
sed 's/demo 1/Git 1/' demo.pot >"$work/git.pot"
sed '/^msgstr "Fichier/,$d' valid/fr.po >"$work/empty/fr.po"
cat >>"$work/empty/fr.po" <<'PO'
msgid_plural "Files %s"
msgstr[0] ""
msgstr[1] ""
PO
cp valid/fr.po "$work/gap/de.po"
cp valid/fr.po "$work/gap/fr.po"
printf 'projects:\n  demo:\n    min_gettext_version: "0.24"\n' >"$work/config.yaml"
(
  cd "$work" || exit 2
  export PATH="$BIN:/usr/bin" LC_ALL=C HOME="$work"
  check_case() {
    for helper in "$BASE" "$CANDIDATE"; do
      "$helper" check-po --no-check-filter "$@" 2>&1
      echo "$helper $?"
    done
    for option in --no-go-format-check --no-go-format-check=true --no-go-format-check=false; do
      "$CANDIDATE" check-po --no-check-filter "$option" "$@" 2>&1
      echo "$option $?"
    done
  }
  for po in */*.po fr.po; do
    msgfmt --check --statistics -o /dev/null "$po"
    echo "$po $?"
  done
  for po in valid/fr.po invalid/fr.po legacy/fr.po warning/fr.po empty/fr.po; do
    check_case --policy=generic --pot-file=no "$po"
  done
  check_case --policy=generic --pot-file=no --config=config.yaml gap
  check_case --policy=git-l10n --pot-file=git.pot fr.po
  PATH=/usr/bin check_case --policy=generic --pot-file=no valid/fr.po
)
```

Use [score.py](score.py) as in the README. Extend targets.json with
trusted at fr.po (same blocker as invalid), empty at empty/fr.po (no
findings), and gap at gap (warning ID 0.24). Record each top-level
identity and severity from the observed run. For disabled and baseline
scoring remove both expected warnings and retain every blocker.

## Unlabelled Git v2.56.0 replay

Repeat [Compare two helpers](README.md#compare-two-helpers) for each
BIN using [the same manifest](manifest-v2.56.0.json). Both binaries
returned 1 in both policies for every release. Default output was
unchanged, including existing completeness failures. The minimum 0.14
migration produced no additional diagnostic. Explicit git-l10n added
exactly the [40 reviewed flag errors](README.md#git-v2560-calibration-before-enabling-trusted-checks)
on 34 entries across seven catalogs. No other changes or tool failures
occurred. These comparisons have no labelled denominators.

For each report.json, the following printed 200 changed lines (all
additions), with SHA-256
`f51da006200bf8df9b878fd7931ec3909dfad8d15b3b83bec5ebe76ad7a6ce78`.

```python
import difflib, hashlib, json

with open("report.json") as f:
    runs = json.load(f)["runs"]
assert runs["default"]["equal"]
for run in runs.values():
    assert run["base"]["exit"] == run["candidate"]["exit"] == 1
    assert run["base"]["stdout_normalized"] == run["candidate"]["stdout_normalized"]
before, after = (runs["git"][side]["stderr_normalized"].splitlines()
                 for side in ("base", "candidate"))
delta = [s for s in difflib.ndiff(before, after) if s.startswith(("+ ", "- "))]
assert all(s.startswith("+ ") for s in delta)
assert sum("format.flags" in s for s in delta) == 40
print(len(delta), hashlib.sha256(("\n".join(delta) + "\n").encode()).hexdigest())
```

## Delivery checks

Compared the candidate in this commit against 0cd118f on macOS with
GNU gettext 1.0 unless specified. Each paired probe checked exit code
and output for baseline versus bare and explicit true, and default
versus explicit false. Disabled checks added no warnings. The enabled
0.24 gap appeared once per invocation, including three-file updates.
The [labelled results](#labelled-cases) account for directive warnings.

| Probe | Baseline / disabled | Enabled |
| --- | --- | --- |
| Three valid demo POs, no POT, normal, -q, -qq, -v | 0 | 0, identical |
| Demo context, no minimum or POT setting only | 0 | 1 |
| Demo context, explicit 0.14 / 0.15 / 0.15.0 | 1 / 0 / 1 | 1 / 0 / 0 |
| Git context, home 0.15 / repository 0.14 | 1 / 1 | 0 / 1 |
| Git missing flag / missing or invalid template | 0 / 2 | 1 / 2 |
| Git order and coverage / valid standalone POT | 1 / 0 | 1 / 0 |
| Core, valid full PO and copy | 0 | 0, two native checks |
| Signed merge inheriting French and adding German, no POT | 0 | 0, three native checks |
| Nested PR context below 0.15 | 0 | 1 |
| Update success / native rejection | 0 / 2 | 0 / 2 |
| Update context below 0.15 or legacy mismatch | 0 | 2 after replacement |

The merge ran in temporary repositories under generic and auto policies
for push and pull_request. Update used fresh fr.po, de.po and zh_CN.po
copies. Compared all three file contents and msgmerge and msgfmt call
logs. Injected the legacy fixture as merge output with msgfmt 0.21,
and tested native rejection with invalid/fr.po, each in positions one
and two. Later files stayed untouched after failure. A real merge of
a template with msgctxt exposed a missing minimum check on the first
file. The corrected check also runs on core copies, inherited blobs
and nested POs. The normal project check still reports this once.
Compare, msg-cat and msg-select (including PO to JSON and back) matched
the baseline exactly on valid inputs.

## Performance

Apple M3 Pro, Darwin 27, Go 1.27.4 darwin/amd64. Use the frozen
[22 catalogs](manifest-v2.56.0.json) and both replay.py commands from
their root. Rotate the baseline, default and disabled order each round.
The table shows three-run wall medians in seconds, highest helper RSS
in MiB and native calls per run. Measure elapsed time with Python
time.perf_counter and RSS via os.wait4 (bytes on macOS). Count calls
in a separate warmup with PATH wrappers logging before exec.

| Policy | 0cd118f | Enabled | Disabled | msgfmt in each mode |
| --- | --- | --- | --- | --- |
| Generic | 1.778 / 39.7 | 3.006 / 44.5 | 1.746 / 42.0 | 22 |
| Git | 1.276 / 38.1 | 2.765 / 43.8 | 1.279 / 36.7 | 23 |

The extra Git invocation compiles the template. No other wrapped
Git or gettext tool ran. The helper checks one PO at a time. All
runs returned 1 with the same differences as the unlabelled replay.

At 5ab6c26 enabled checks added 1.11 s generic and 1.42 s Git.
The table shows a repeat after the standalone compatibility fix,
adding 1.23 s and 1.49 s with identical output. Profiling the
snapshot calibration with go test -cpuprofile and -memprofile showed
0.67 CPU seconds in decodePoCatalog (0.36 scanning and 0.29 decoding
fields), 0.21 in checkTrusted and 179 MiB cumulative allocations
in effectiveFlags. This extra processing remains a cost on large POs.

Smaller controls below used the same rotation, with wrappers active
during measurement and integration tests running concurrently. Each
cell gives median milliseconds and maximum MiB. Counts include only
msgfmt and msgmerge, excluding Git and make. The demo directory held
three copies of valid/fr.po. Explicit config set demo to 0.15.

| Control | 0cd118f | Enabled | Disabled | Calls per run |
| --- | --- | --- | --- | --- |
| demo.pot | 265 / 14.8 | 239 / 14.7 | 271 / 14.8 | 3 |
| No POT | 229 / 14.5 | 220 / 14.7 | 225 / 14.8 | 3 |
| No POT with config | 179 / 14.9 | 167 / 15.2 | 171 / 15.0 | 3 |
| Core copy of fr.po | 288 / 14.8 | 218 / 14.5 | 239 / 14.6 | 3 |
| Three-file update | 254 / 14.3 | 264 / 14.8 | 242 / 15.0 | 6 |
| PR merge, auto, no POT | 821 / 16.9 | 844 / 17.6 | 864 / 16.2 | 3 |

Final checks passed with make lint, make ut, make gh-ut, make it and
make gh-it (42 scripts and 439 tests in each integration run). All 15
format-eval Python tests passed. Repeating the eight labelled cases
on all eleven gettext releases reproduced the scores above.
