# Git PO header compatibility

## Pre-enablement replay

At 2026-12-23 03:27:39 UTC, `git ls-remote --symref https://github.com/git-l10n/git-po.git HEAD`
returned `refs/heads/master` and the full commit recorded below. A second
lookup agreed. All six peeled tag commits matched the release pins.
The active commit and release objects were present in the local mirror.

The baseline is 7345ec68a31bd3dee6e12c2db48720bede34eb0f. The first
candidate ef64ea0e3a5adbf350f95485e3a197ef931ce5e6 still warned on missing
transfer encoding. Both v2.56.0 (0/22 missing) and master (0/23 missing)
support rejecting a missing field. The second candidate is the commit
adding this report, with that single severity change. Both runs found
the same three language errors across 125 files. Go 1.27.4 darwin/amd64,
GNU gettext 1.0, LC_ALL=C. The reference clock is the freeze instant
above. None of these rules consult wall time.

The table gives baseline and candidate generic exit codes, unchanged
error count and additional Git policy result. Both binaries used
`check-po --pot-file=no --report-typos=none --no-check-filter` in an
isolated directory. Generic output matched byte for byte. Of 57 existing
failures, 56 included one obsolete-entry error each. The zh_TW catalogs
in v2.30.0 and v2.50.0 had 16 and 10 previous-context compatibility
errors respectively. The latter also had obsolete entries. The v2.30.0
ca parser warning at line 15397 remained unchanged (exit 0).

A dash means no added diagnostic and policy status 0. Each **pt** is one
expected Language error (`header.locale-mismatch`, policy status 1).
These three pt_PT files declared pt and already exited 1 for obsolete
entries. The combined exit code therefore stays unchanged for every
row. The correction to pt-PT in 408985d301 passes. No unexpected losses,
extra duplicates or false positives occurred. This gate covers candidate
rules before CLI integration. Recheck actual defaults at integration.

## 07A replay after enabling the defaults

The default and explicit generic commands at
7fc32971f3803bc37eba24ca8e0c3335470d2f01 were replayed against the
same baseline, environment and seven frozen trees below. All 125 exit
codes matched. Generic output matched byte for byte. The default output
matched after removing exactly one new Language diagnostic from each
of v2.10.0, v2.20.0 and v2.30.0 for po/pt_PT.po. These three genuine
region mismatches are expected historical compatibility changes. The
22 release and 23 active catalogs had no added findings. No existing
diagnostics disappeared. The independent labels below had no false
positives, misses or duplicate matches.

An additional CLI check used fr.po with a Gitk, missing, blank or
duplicate project declaration or no header. Each translated `--3way`
as `-3way`. Across check-po and local, push, pull_request and
pull_request_target check-commits, all 50 combinations returned 1 and
reported both the header issue and typo with `--report-typos=warn`.
Only the 25 runs with a fixed template reported its extra message.
The other 25 used `--pot-file=no`.

The bare repository test in t0046 uses the full range ending at the
merge. An initial single-commit invocation omitted the final comparison.
The range now checks the inherited path at the merge, the original
revision after repair and unchanged refs, HEAD and absence of an index.
The missing template, restored template and repaired translation give
2, 1 and 0 respectively with Go format checks on or off.

On two clean clones of the test repository at d9a98fc126b3, both
binaries gave identical output for zh_CN.po with `--pot-file=po/git.pot`.
`check-po --core --report-file-locations=none` retained the existing
typo failures (1), and `update` succeeded (0) with identical PO bytes.

`make lint`, `make ut`, `make gh-ut`, `make gh-it`, `make it` and
`make test` all passed. Each integration run covered 445 tests in 42
scripts, including the dual standalone POT errors in t0011 and t0046.

## 07B replay with advice

The checker at b2457ffefe0f63dc89d474a61a24159033d53b87 and the
build adding this report gave the same results against the original
baseline and unchanged manifest. The following counts apply to the
individual paths below. Every row retained its 07A exit status.

| Source | Files | Exit 1 before / after | Added language errors | New advice |
| --- | ---: | ---: | ---: | ---: |
| v2.10.0 | 12 | 7 / 7 | 1 | 0 |
| v2.20.0 | 13 | 9 / 9 | 1 | 0 |
| v2.30.0 | 17 | 9 / 9 | 1 | 0 |
| v2.40.0 | 18 | 7 / 7 | 0 | 0 |
| v2.50.0 | 20 | 8 / 8 | 0 | 0 |
| v2.56.0 | 22 | 13 / 13 | 0 | 0 |
| frozen master | 23 | 4 / 4 | 0 | 0 |

Explicit generic output remained byte-identical. Removing the three
expected pt_PT findings reproduced the entire baseline output in default
mode. No lost checks, duplicate matches, false alarms on active files
or unexplained changes remained. All independent labels passed.

The field replay fixes the clock at the freeze instant. CLI runs use
system time. Neither produced revision or contact noise. Both v2.56.0
and master use one form (`plural=0`) for zh_TW and two (`plural=(n != 1)`)
for zh_CN. Only zh_TW triggers the single-form check. The corpus run
disables comparison, so template dates were tested separately.

All six [offline examples](../README.md#choosing-a-project-and-template)
exited 0 after staging the Gitk fixture and setting the required filter.
Checking Gitk with default Git rules and checking a French PO declaring
de each returned 1. Omitting the strict POT path returned 2.
Different 2025 and 2026 template dates
produced one verbose notice each in strict mode and both simulated PR
events, none with local settings, on push or at normal verbosity.
Three placeholder fields gave three merged warnings (0).
Local comparison and `update` matched the baseline (0 and identical PO bytes).

During development the snapshot test failed on an unrelated filter
check. Isolating the fixture from filters fixed it. A concurrent unit
run also lost `test/test-results` to integration cleanup. Both retries
passed. The final sequential runs of `make lint`, `make ut`, `make gh-ut`,
`make gh-it`, `make it` and `make test` all passed. Each integration run
covered 445 tests in 42 scripts.

## Independent labels

The table-driven tests in util supply the literal inputs and oracles.
Each error below contributes status 1, warnings and passes contribute 0.
The offline run includes the following suites.

| Test | Mode and inputs | Expected additions |
|---|---|---|
| GitDeclarations, IndependentDuplicateDeclarations | Git PO and standalone POT, missing or repeated header, Gitk, blank or repeated project | One structure or project error, one per duplicated field on PO. Generic adds zero |
| GitLocale, GitLocaleDeclarations | Git PO, pt-PT, PT-pt, zh-Hans, missing or malformed language, region changes, extensions | Normalized matches pass. One error per invalid name, missing value or mismatch. One review warning for a matching base with extension |
| GitMIME, GitMIMENative | Git PO, quoted parameters, repeated charset, missing or invalid encoding | Legal quoting passes. One error per invalid Content-Type or transfer field, including missing 8bit. Native diagnostics preserved |
| GitUTF8, GitUTF8PartialDecode | Git PO, raw bad bytes, split escapes, fuzzy, obsolete and plural values | One raw error per affected line, one per independently invalid decoded value. Complete sequences and obsolete escapes pass |
| MergeGitEvidence | Formats on and off, native duplicates and ambiguous evidence | One error per unique match. Unmatched evidence retained |
| AssessGitPot | Gitk and three case mistakes, missing config docs | One project and three config errors. Missing docs retain project error and return 2 |
| ReplayGitk | quotedMIME with canonical charset and no context, same bytes for all modes | Old generic and explicit generic PO pass (0). Candidate Git PO adds one project error (1). Standalone POT changes from unsupported (2 in both generic checks) to one project error (1). As a comparison template the snapshot still loads (0) |
| RevisionAdvice, ContactAdvice, MergeHeaderAdvice | Fixed UTC, full placeholders, names, lists and URLs | One warning per placeholder, invalid date or date over 24 hours ahead. Boundary passes |
| SnapshotDate, OptionalSnapshotDate | Replaced files and changing download responses | One verbose notice per differing final instant. Equivalent or unavailable dates pass silently |
| PluralAdvice | Active zh_TW, zh_CN, bg and ambiguous or unreliable samples | Only observed multiple forms in matching zh_TW warn. Range errors still fail once |

## Offline reproduction

Use absolute paths. Build in a fresh temporary directory from this checkout.
No environment variables are needed for the small repository test. Omitting
both binaries still checks the manifest and policy outcomes. Restore missing
objects by original OID from a trusted mirror and rerun with the same file.
A changed manifest must be restored before continuing. Never resolve master
again to repair the corpus.

```sh
d=$(mktemp -d)
mkdir "$d/src"
git archive 7345ec68a31bd3dee6e12c2db48720bede34eb0f | tar -x -C "$d/src"
(cd "$d/src" && go build -o "$d/base" .)
go build -o "$d/candidate" .
LC_ALL=C HEADER_REPO="$PWD/../git-po" \
HEADER_MANIFEST="$PWD/docs/po-header-compatibility.md" \
HEADER_BASE="$d/base" HEADER_GENERIC="$d/candidate" \
go test ./util -count=1 -run 'Test(Frozen|ReplayGitk|GitMIME|GitUTF8|GitLocale|GitDeclarations|IndependentDuplicateDeclarations|AssessGitPot|MergeGitEvidence|RevisionAdvice|ContactAdvice|PluralAdvice|MergeHeaderAdvice|.*SnapshotDate)'
```

## Manifest and per-language results

|Source|Count or path|Commit or blob|Exits|Errors|Added|
|---|---|---|---|---|---|
|v2.10.0|12|6ebdac1bab966b720d776aa43ca188fe378b1f4b|||
|v2.10.0|po/bg.po|ce75f39936a035deb5b7a8dcaedbb161df0531b9|0/0|0|-|
|v2.10.0|po/ca.po|30e00e2b5886a34edc33fb528195241290c44cf5|0/0|0|-|
|v2.10.0|po/de.po|d50cb1b608f9cba4a757086d64dfa9ab1c33e961|1/1|1|-|
|v2.10.0|po/fr.po|aeb4155972c8e676f23ab4e32b67b7a531557dd8|1/1|1|-|
|v2.10.0|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|v2.10.0|po/it.po|9080219446b4361018e2fb4349d7dac667403fbc|1/1|1|-|
|v2.10.0|po/ko.po|d89a6fbb6c9eb901fa9b928df03ea4bdb84c9d67|0/0|0|-|
|v2.10.0|po/pt_PT.po|13610a0aa983cf6a09486fe3279aa091f4a0f5d8|1/1|1|pt|
|v2.10.0|po/ru.po|617e5f54f0fb90287071efd9f6833448d2f1326a|0/0|0|-|
|v2.10.0|po/sv.po|9928603dd65f6338d5aadc65a80a938dcf1c6b91|1/1|1|-|
|v2.10.0|po/vi.po|0ea7d87f8550b0e5237a7e26ef5a8146de16852f|1/1|1|-|
|v2.10.0|po/zh_CN.po|ac7f5b4cb1be7b0f1a542ae4fb65b2aafbd48d2a|0/0|0|-|
|v2.20.0|13|5d826e972970a784bd7a7bdf587512510097b8c7|||
|v2.20.0|po/bg.po|814d40a962ca14e7b28e70bca272364102b261ba|0/0|0|-|
|v2.20.0|po/ca.po|f473bb86f610339f874bdb531c86d177e1598e27|1/1|1|-|
|v2.20.0|po/de.po|d5113434a72a7333e0bd5d83582f2d3b5742aac9|1/1|1|-|
|v2.20.0|po/es.po|204bf9e143e4fe0b70e8e5ad45a569974d621416|1/1|1|-|
|v2.20.0|po/fr.po|a2008b65c76d405f73966873bca6404d199f66d7|1/1|1|-|
|v2.20.0|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|v2.20.0|po/it.po|9080219446b4361018e2fb4349d7dac667403fbc|1/1|1|-|
|v2.20.0|po/ko.po|dcfe21c223513488116977ed03ac624c2ff4f200|0/0|0|-|
|v2.20.0|po/pt_PT.po|8a2d55a8b6664056dbbd8781ebf9d3e883c7b54d|1/1|1|pt|
|v2.20.0|po/ru.po|653628f4589809c641afce49265970c618412e22|0/0|0|-|
|v2.20.0|po/sv.po|98244c0e99a6dcbef1d8c2b8b1cb161d6f57a795|1/1|1|-|
|v2.20.0|po/vi.po|bbdeb5c58a11651af5cee2852f6dc1c539823ce3|1/1|1|-|
|v2.20.0|po/zh_CN.po|912083e9ede18c0f31122fdd52dfa6c113747a6d|0/0|0|-|
|v2.30.0|17|71ca53e8125e36efbda17293c50027d31681a41f|||
|v2.30.0|po/bg.po|d73e84c8f8ffe42729eed0e30f5df0bcb6eff0d3|0/0|0|-|
|v2.30.0|po/ca.po|2131ed7fa3b40d6bb1ad3cfd6f71e7b985b4587d|0/0|0|-|
|v2.30.0|po/de.po|e1f4149b33a570a383aa4b72b5e2eccc9713c76e|0/0|0|-|
|v2.30.0|po/el.po|703f46d0c7c3880c2ec503a45ed95c18c4f9c3ff|0/0|0|-|
|v2.30.0|po/es.po|41a72ca6fbdb249fe1bfadc7a37c73e2419c9084|1/1|1|-|
|v2.30.0|po/fr.po|f0191c219bc8f0bdf0478704b7a0307b246f13e8|1/1|1|-|
|v2.30.0|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|v2.30.0|po/it.po|8f793659f5131eb9e3e4c4c19e9300ff4601f976|1/1|1|-|
|v2.30.0|po/ko.po|dcfe21c223513488116977ed03ac624c2ff4f200|0/0|0|-|
|v2.30.0|po/pl.po|99517bdbe050593c3d80b036f4857aa33025cb8b|1/1|1|-|
|v2.30.0|po/pt_PT.po|61ff13f028cffacebfedb49c1efa38f1183a4ba8|1/1|1|pt|
|v2.30.0|po/ru.po|a77b462e62398b8794767b02d65a3af2902fa29b|0/0|0|-|
|v2.30.0|po/sv.po|f7766d72e53de6ecb3978959747574ccb8352607|1/1|1|-|
|v2.30.0|po/tr.po|30f4c35c905be667ca211c78028eb629dff1bece|0/0|0|-|
|v2.30.0|po/vi.po|65df3d0c4ecb35c167e27e8c2affd1e6d7e642ff|1/1|1|-|
|v2.30.0|po/zh_CN.po|b30a1e57046d9652a3ffade5f08b267a3a19c1b9|0/0|0|-|
|v2.30.0|po/zh_TW.po|960f7164ab26fbc86a8cf7f26187c5a78ead9e16|1/1|16|-|
|v2.40.0|18|73876f4861cd3d187a4682290ab75c9dccadbc56|||
|v2.40.0|po/bg.po|daec1326c06dd1597266c67d01b61b85312f54be|0/0|0|-|
|v2.40.0|po/ca.po|c6d2dd6ecc6138ded82d147b52dd549272830f52|1/1|1|-|
|v2.40.0|po/de.po|7559a8c64e4eb799110aa7142a35656c30cdb2b6|1/1|1|-|
|v2.40.0|po/el.po|703f46d0c7c3880c2ec503a45ed95c18c4f9c3ff|0/0|0|-|
|v2.40.0|po/es.po|1ff5ff3911d05b08d4c21be46ce8572b22e6c1dd|0/0|0|-|
|v2.40.0|po/fr.po|f032441614dfecc3848cea6f314588cb7bebd797|0/0|0|-|
|v2.40.0|po/id.po|e468b6d9b82445b1eaea1dfe238d8920c0f9d5b0|0/0|0|-|
|v2.40.0|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|v2.40.0|po/it.po|c31560834d8f2bafc6bcc9d8f50b3551d2ba6478|1/1|1|-|
|v2.40.0|po/ko.po|5d190e523808647999e8227d7cd2b08317d314e6|0/0|0|-|
|v2.40.0|po/pl.po|0ec127e14cce0e953a7cf8d8ea4c850ad06b4cf7|1/1|1|-|
|v2.40.0|po/pt_PT.po|32142531bbda0fc671d1f4897333dd0aa0bc2880|0/0|0|-|
|v2.40.0|po/ru.po|803208c4d52d855f36dc9fe493dc95a6c75390e9|0/0|0|-|
|v2.40.0|po/sv.po|0ba8585b766d55944805a57753b00a077c6d566f|0/0|0|-|
|v2.40.0|po/tr.po|a24a7ae9cb42a8bf1e98e7a6ae3bc5304cef5c10|0/0|0|-|
|v2.40.0|po/vi.po|d673745ac5b73adc8b2743b53cdfaba9936f2ff4|1/1|1|-|
|v2.40.0|po/zh_CN.po|2b88f9b78146c7097d193af0092db9d33443916d|0/0|0|-|
|v2.40.0|po/zh_TW.po|aa59a8e93334a8c9060646569404af2191304d8f|1/1|1|-|
|v2.50.0|20|16bd9f20a403117f2e0d9bcda6c6e621d3763e77|||
|v2.50.0|po/bg.po|a6410662c39baff198317c1981eb65b06e29d384|0/0|0|-|
|v2.50.0|po/ca.po|ace9b3ca460a68008da37ac04a5f958400b4b868|1/1|1|-|
|v2.50.0|po/de.po|6b65bb618076f855ca0e4d607ef6fff4879cc16f|0/0|0|-|
|v2.50.0|po/el.po|703f46d0c7c3880c2ec503a45ed95c18c4f9c3ff|0/0|0|-|
|v2.50.0|po/es.po|1ff5ff3911d05b08d4c21be46ce8572b22e6c1dd|0/0|0|-|
|v2.50.0|po/fr.po|7b5cc9bbc50e36daac3df06a25481e7679100729|1/1|1|-|
|v2.50.0|po/ga.po|c03f63756eb34b6af63199a7b5ef83cf94035cf1|1/1|1|-|
|v2.50.0|po/id.po|d318019bc9dd1e980e658c8a9394110fe5c430a0|0/0|0|-|
|v2.50.0|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|v2.50.0|po/it.po|20fd8bb28d85899b103b7911971277aa28e389b7|1/1|1|-|
|v2.50.0|po/ko.po|7a6847f023671141814b201f7acc23a92bc79d30|0/0|0|-|
|v2.50.0|po/pl.po|0ec127e14cce0e953a7cf8d8ea4c850ad06b4cf7|1/1|1|-|
|v2.50.0|po/pt_PT.po|32142531bbda0fc671d1f4897333dd0aa0bc2880|0/0|0|-|
|v2.50.0|po/ru.po|3e56eb546eadf320c95d9a358c337ae22beb421f|0/0|0|-|
|v2.50.0|po/sv.po|42c357e54f093ef1069dfbe26db2c5c87c916355|0/0|0|-|
|v2.50.0|po/tr.po|9f5edc1d0c32eaa72df27cd84b676c0d7c4ef480|0/0|0|-|
|v2.50.0|po/uk.po|5ae839fde0b08b149033be9bab544ce3d60dbdf0|0/0|0|-|
|v2.50.0|po/vi.po|803a68e1b6025dd53fa1e8db97a88ce36b8fe024|1/1|1|-|
|v2.50.0|po/zh_CN.po|139ae331dc4af11743fa2efa9c9f8162f6a14c10|0/0|0|-|
|v2.50.0|po/zh_TW.po|4fcbb71f8bd04f0bbc34d6f82cac3adebda111cd|1/1|11|-|
|v2.56.0|22|a018953688f1b10bddf91bff8747068f5f4746a4|||
|v2.56.0|po/af.po|2a3c9b981a63b6e156621ed344ff5c2f0af13f43|0/0|0|-|
|v2.56.0|po/bg.po|e11e53618242d5dbeeab1ff15707c7ec88c907cc|0/0|0|-|
|v2.56.0|po/ca.po|ed1c237bfe60b36058a90723ed9e03f7074e49e6|1/1|1|-|
|v2.56.0|po/de.po|6b65bb618076f855ca0e4d607ef6fff4879cc16f|0/0|0|-|
|v2.56.0|po/el.po|703f46d0c7c3880c2ec503a45ed95c18c4f9c3ff|0/0|0|-|
|v2.56.0|po/es.po|aa1bb9bf9092df6a0dfaa6b5f4a1fa13b1de9239|0/0|0|-|
|v2.56.0|po/fr.po|e31fc5dfed3872a42a1dd89d7371e11cca0d7126|1/1|1|-|
|v2.56.0|po/ga.po|f92d70c66aeccfd15afb779320e56ab06b7110bf|1/1|1|-|
|v2.56.0|po/id.po|7d7b966354cd7588480aef47727975acc8aa957a|1/1|1|-|
|v2.56.0|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|v2.56.0|po/it.po|b5ccd8c7317e31b333b93f6264c21de1b26234af|1/1|1|-|
|v2.56.0|po/ko.po|7a6847f023671141814b201f7acc23a92bc79d30|0/0|0|-|
|v2.56.0|po/pl.po|0ec127e14cce0e953a7cf8d8ea4c850ad06b4cf7|1/1|1|-|
|v2.56.0|po/pt_BR.po|85f49b3b4c488fa39e07de598356e142167d7ec9|1/1|1|-|
|v2.56.0|po/pt_PT.po|32142531bbda0fc671d1f4897333dd0aa0bc2880|0/0|0|-|
|v2.56.0|po/ru.po|e8845ca2c0e0f97b1ad07674114291022e8b3b85|0/0|0|-|
|v2.56.0|po/sv.po|5615e044dc1c854cfcd8a015153ec832a0b2894c|1/1|1|-|
|v2.56.0|po/tr.po|2065ad68a46c7868ecb2fe76b79c99c43539365f|1/1|1|-|
|v2.56.0|po/uk.po|15eeb9d61e446d12ddc97fac55805ebec78a9502|1/1|1|-|
|v2.56.0|po/vi.po|f91a7de8102081f80403cfe62b3e0b377fd6f61d|1/1|1|-|
|v2.56.0|po/zh_CN.po|9a485ba41d4b87ad6285d6517b6792f7f2d21d06|1/1|1|-|
|v2.56.0|po/zh_TW.po|87a8faca9394ea5590073726af158add4f6a834d|0/0|0|-|
|master|23|be38539fbd77a80afb21fa2096ac8d85c762a077|||
|master|po/af.po|2a3c9b981a63b6e156621ed344ff5c2f0af13f43|0/0|0|-|
|master|po/bg.po|b79e9c28c183f646cd22ac925a78307d61238f0f|0/0|0|-|
|master|po/ca.po|47ce8834fc908bd3c3d17fa3d9ee0405b6cb52d9|0/0|0|-|
|master|po/de.po|6b65bb618076f855ca0e4d607ef6fff4879cc16f|0/0|0|-|
|master|po/el.po|703f46d0c7c3880c2ec503a45ed95c18c4f9c3ff|0/0|0|-|
|master|po/es.po|aa1bb9bf9092df6a0dfaa6b5f4a1fa13b1de9239|0/0|0|-|
|master|po/fr.po|697d0917509e8de2e02a9d0f2adf465f9123f7de|0/0|0|-|
|master|po/ga.po|d758f9452b5a55733cb1e60c1bfbd9dc840b8b20|0/0|0|-|
|master|po/id.po|e9604038711261336c550c6d61ae6626a497bc0a|0/0|0|-|
|master|po/is.po|b8b34fd65eff39813762ca3bd657ee3f3975b046|1/1|1|-|
|master|po/it.po|b5ccd8c7317e31b333b93f6264c21de1b26234af|1/1|1|-|
|master|po/ja.po|fa2196cf36d760c1619231d7088615e20ae4f4fb|0/0|0|-|
|master|po/ko.po|7a6847f023671141814b201f7acc23a92bc79d30|0/0|0|-|
|master|po/pl.po|0ec127e14cce0e953a7cf8d8ea4c850ad06b4cf7|1/1|1|-|
|master|po/pt_BR.po|0474f4b1909b3076b6cb4cea9d91817f23ed86fe|0/0|0|-|
|master|po/pt_PT.po|32142531bbda0fc671d1f4897333dd0aa0bc2880|0/0|0|-|
|master|po/ru.po|e8845ca2c0e0f97b1ad07674114291022e8b3b85|0/0|0|-|
|master|po/sv.po|6a16d1979cb326c3015086c7d4108f2e27aee6b4|0/0|0|-|
|master|po/tr.po|f25117a25b1a8d09fb74f61b9cfbe940f8750291|0/0|0|-|
|master|po/uk.po|9843a00cf34ace7e9fd213eeaa5e27a9c038a4f7|0/0|0|-|
|master|po/vi.po|f91a7de8102081f80403cfe62b3e0b377fd6f61d|1/1|1|-|
|master|po/zh_CN.po|d23a3e995eb08bebb45a18e1fe4cf9a89defb85b|0/0|0|-|
|master|po/zh_TW.po|e6c9139dd2577028c6b9c5b290d904ab108b3400|0/0|0|-|
<!-- end -->
