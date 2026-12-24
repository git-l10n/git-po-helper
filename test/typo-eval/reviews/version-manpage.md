# Version and manual page checks on Git v2.56.0

The baseline is git-po-helper `941d940de96fcb5eb98e7907e99a052e1ee6314c`.
The candidate is the default build with `literal.version` and
`literal.manpage` enabled. Neither build uses offline tags.
Git v2.56.0 (`a018953688f1b10bddf91bff8747068f5f4746a4`) supplies
both the command list and the frozen catalogs. The template was built
with GNU gettext 1.0. Both binaries used Go 1.27.4 on darwin/amd64.

## Labeled fields

The 229 existing cases retained the same field outcomes and diagnostics.
Six still need review. The [four additional cases](version-manpage.json)
pair two previously missed translations with corrected controls. The
controls are synthetic. Each original is scored on one field only.

| Cases | Checker | TP | FN | TN | FP | Pending |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Existing | Both | 122 | 0 | 101 | 0 | 6 |
| Additional | Baseline | 0 | 2 | 2 | 0 | 0 |
| Additional | Candidate | 2 | 0 | 2 | 0 | 0 |

## Catalog differences

The full checks used all 22 tracked PO files with the generated template.
The frozen replay also checks the three reference copies. The two added
diagnostics below are the same original entries used in the additional
cases, so they do not provide independent accuracy evidence.

- `po/ko.po` changes the cURL delegation threshold in `http.c` from
  `7.22.0` to `7.44.0`. The latter number belongs to the neighboring
  public key pinning message.
- `po/it.po` translates “allow calling of grep(1) (ignored by this build)”
  as “consenti”. The missing `grep(1)` reveals an omission. A reviewer
  must also restore the build qualification.

Neither check flagged the Irish spacing in `grep (1)`, `git-pull (1)`
or `git-rev-list (1)`. No diagnostics disappeared. The remaining 20
languages had no changes. Full-file exit codes stayed the same. Both
affected files already had unrelated errors.

The separate `po-2.31.1` integration fixtures also expose a cURL
`7.19.4` to `7.44.0` substitution in both Bulgarian and European
Portuguese. The Portuguese `git-branch(1)` to `git-pull(1)` change now
produces one manual page diagnostic in place of the legacy word mismatch.
These historical examples are outside the release counts above.

## Active check timing

One pass alternated which binary ran first for each language, with
location checks enabled. Total wall time was 21.96 s for the baseline
and 21.62 s for the candidate. Other tests ran concurrently, so these
measurements describe this run only. They cannot establish a speedup.
Times below are seconds, rounded independently.

| Language | Baseline | Candidate | Added | Removed |
| --- | ---: | ---: | ---: | ---: |
| af | 0.824 | 0.800 | 0 | 0 |
| bg | 0.897 | 0.924 | 0 | 0 |
| ca | 0.901 | 0.938 | 0 | 0 |
| de | 0.807 | 0.749 | 0 | 0 |
| el | 0.430 | 0.400 | 0 | 0 |
| es | 0.909 | 0.744 | 0 | 0 |
| fr | 0.777 | 0.900 | 0 | 0 |
| ga | 0.838 | 0.886 | 0 | 0 |
| id | 0.816 | 0.863 | 0 | 0 |
| is | 0.212 | 0.205 | 0 | 0 |
| it | 0.678 | 0.659 | 1 | 0 |
| ko | 0.789 | 0.643 | 1 | 0 |
| pl | 0.809 | 1.080 | 0 | 0 |
| pt_BR | 1.592 | 1.452 | 0 | 0 |
| pt_PT | 1.144 | 1.214 | 0 | 0 |
| ru | 1.188 | 0.950 | 0 | 0 |
| sv | 1.582 | 1.814 | 0 | 0 |
| tr | 1.476 | 1.352 | 0 | 0 |
| uk | 1.327 | 1.402 | 0 | 0 |
| vi | 1.331 | 1.345 | 0 | 0 |
| zh_CN | 1.190 | 1.186 | 0 | 0 |
| zh_TW | 1.445 | 1.118 | 0 | 0 |

## Reproduce

Set `git_po` to the physical absolute path of a clean Git v2.56.0
checkout. Run from the helper root with the candidate changes present.
The snapshot manifest's historical baseline identifies the corpus.
Use the explicit binary arguments below for this comparison.

```sh
set -e
work=$(mktemp -d)
test "$(git -C "$git_po" rev-parse HEAD)" = a018953688f1b10bddf91bff8747068f5f4746a4
make -C "$git_po" po/git.pot
python3 -B test/typo-eval/freeze.py "$git_po" "$git_po/po" "$work/snapshot"
mkdir "$work/src"
git archive 941d940 | tar -x -C "$work/src"
(cd "$work/src" && go build -o "$work/base" .)
go build -o "$work/final" .
jq -s add test/typo-eval/reviews/*.cases.json \
    test/typo-eval/reviews/version-manpage.json >"$work/cases.json"
python3 -B test/typo-eval/replay.py "$work/snapshot" "$work/results" \
    --baseline "$work/base" --candidate "$work/final" \
    --candidate-revision "941d940+14A" --cases "$work/cases.json"
(
    cd -P "$git_po"
    set -- base final
    for file in po/*.po
    do
        for bin in "$@"
        do
            status=0
            LC_ALL=C "$work/$bin" check-po --pot-file="$PWD/po/git.pot" \
                --report-typos=error "$file" >"$work/$bin.log" 2>&1 || status=$?
            test "$status" -le 1
            echo "$file $bin $status"
        done
        diff -u "$work/base.log" "$work/final.log" || test "$?" = 1
        set -- "$2" "$1"
    done
)
```
