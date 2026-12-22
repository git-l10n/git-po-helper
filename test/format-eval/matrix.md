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
