# Translation regression replay for Git 2.56

## Inputs

Compared git-po-helper `b43a77c` and `cfa21aa` on macOS with Go 1.27.4,
Git 2.98.0.rc1.341.g74b56ebf34 and GNU gettext 1.0. Both binaries were
built with `go build` and used an explicit local POT. The template came
from pot-changes `a6c02e3f01c47c9c5e6dc6a85392ba89a66a36f9:po/git.pot`.
Its SHA-256 was `dbccc1a6fe8793c401922564906222e136d85a1383eee8b7145635c35ad664e4`.

The local git-po repository retained PR heads but not the original CI
base for each run. Use these fixed B commits for the replay.

- PRs 933–946 use `54c2884e8bbeadad99fad1631bdd8787f5c4ed51`, before
  the integrated translations.
- PRs 947 and 948 share a head and use its parent
  `01763f5d06238b4835db6706b0011fe0fcf7b20b`.
- PR 949 uses `e9faf1162539fc1a12265e9b4f6f04c19ab4f507`, before both
  Afrikaans commits.

Run each binary from git-po with the same absolute template path.

```sh
git -C "$POT_CHANGES" show a6c02e3f:po/git.pot >"$template"
git merge-base --all "$B" "$H"
"$helper" check-commits --pot-file="$template" \
    --github-action-event=pull_request_target -- "$B..$H"
```

## Results

Both versions produced identical exit codes and ERROR lines. Of 17
ranges, 12 had comparable catalogs, four added a language and one
changed only contributor instructions. Repeated heads and successive
submissions are separate runs. A dash indicates no historical comparison.

| PR | Locale | M | H | Modified | Exit |
| --- | --- | --- | --- | ---: | ---: |
| 933 | pt_BR | `12cb6293d6288865c1a133cf22accbaf99d13eb6` | `a0fed2560d7bff03539436fc99d5471e546ac427` | — | 1 |
| 934 | id | `d38352cd43ab9745686d697872408bc3249a153f` | `af858125aa801b31a24427c163ddea6d3d900ddf` | 3 | 1 |
| 935 | sv | `12cb6293d6288865c1a133cf22accbaf99d13eb6` | `0e8e6875fd2eabeb6b8fcbdca2990cce0bf0ad39` | 10 | 1 |
| 936 | ca | `fa7f9290efe2bd22dd736689597b474b93798e11` | `a5450a621495fc1825c34a3eb262f526aea3d4de` | 401 | 1 |
| 937 | ca | `fa7f9290efe2bd22dd736689597b474b93798e11` | `1c6a439747b8b177725c4c42f403ecb9449a7f6b` | 401 | 1 |
| 938 | ca | `fa7f9290efe2bd22dd736689597b474b93798e11` | `5249a51e222b408cbadc92c68bb2897429795eeb` | 401 | 1 |
| 939 | ca | `12cb6293d6288865c1a133cf22accbaf99d13eb6` | `f045c90affc2a62b3c5fde80ed42cb8cd7bc6e92` | 401 | 1 |
| 940 | fr | `47ce80527c56f462cb97db4ca8125342204d3783` | `e71bb4e2409039457858b2236d9c533737a9fe7f` | 113 | 1 |
| 941 | tr | `47ce80527c56f462cb97db4ca8125342204d3783` | `32437609d64d656e292dccab120aa3f2da55296c` | 45 | 1 |
| 942 | zh_CN | `f0ef1b96a076d08dc972a8d2cb0d1cfd60931eb6` | `27942d83d577b197af45ee625256f8d75b7f0514` | 9 | 1 |
| 943 | — | `3bc0341126508f78f5869cbfc0005e987efdf0c7` | `3af43c4ec43e80a40bdd31bd16cc42732f2baac0` | — | 0 |
| 944 | ca | `d38352cd43ab9745686d697872408bc3249a153f` | `e128a457f07d7cb842c21affe9e4e3814467a3af` | 405 | 1 |
| 945 | ga | `d38352cd43ab9745686d697872408bc3249a153f` | `9638352155afc101aa74b45ea4515dbbf695a82b` | 2 | 1 |
| 946 | uk | `d38352cd43ab9745686d697872408bc3249a153f` | `609e0a7bb813322fbd935ade9f7d01b6e8e85fa6` | 1 | 1 |
| 947 | af | `01763f5d06238b4835db6706b0011fe0fcf7b20b` | `5a54676e31148d14827e322de7a93164b8f1e34a` | — | 1 |
| 948 | af | `01763f5d06238b4835db6706b0011fe0fcf7b20b` | `5a54676e31148d14827e322de7a93164b8f1e34a` | — | 1 |
| 949 | af | `e9faf1162539fc1a12265e9b4f6f04c19ab4f507` | `012a78104c7c6a001585b7b615b3d0d7f096aa39` | — | 1 |

The template contained 6,471 messages. Every comparable baseline had
6,302 complete and 169 missing. PRs 936–939 had 6,465 complete, six
missing and two extra at H. Other comparable heads had 6,469 complete,
two missing and seven extra. The static POT checks account for these
failures. PR 949 had full final coverage but an intermediate commit
contained obsolete entries.

For an independent check, use `msgen` on T, remove flag comments from
the in-memory copies of the template and PO files to avoid expansion
of C format macros, and compile with `msgfmt`. Compare the original and
translated byte strings in the MO tables, including context and plural
separators. Coverage and modification counts agreed for every compared
catalog. The four earlier Catalan submissions shared 6,302 keys with
M and T. Each other compared head shared 6,300. Additions relative to
M were excluded from the completed count. Repeating the candidate run
with `-v` also confirmed all 25 matrix cells against MO membership in
each of the 12 comparisons. The only nonzero transitions were as follows.

| PR group | Missing → missing | Missing → complete | Complete → missing | Complete → complete |
| --- | ---: | ---: | ---: | ---: |
| 936–939 | 6 | 163 | 0 | 6,302 |
| Other comparable heads | 0 | 169 | 2 | 6,300 |

Also replayed the 13 integrated non-merge PO commits from
`git rev-list --reverse --no-merges v2.55.0..l10n-2.56.0-v1 -- 'po/*.po'`
using each parent as B. Both versions returned 1 for twelve ranges
and 0 for the final Afrikaans correction, with identical ERROR lines.

Neither sample produced losses, new fuzzy entries, new source matches,
unknown counts or plural reviews in the final run. There were no new
blocks. These samples cannot establish recall or calibrate the technical
term exceptions. Positive cases are covered by the transition tests
and `test/t0047-translation-regression.sh`. An earlier replay exposed
a lookup mismatch on escaped strings, including 664 unknown entries in
the Indonesian head. The corrected replay matched all of them.
