# Profiling check-po with Go pprof

On macOS arm64, a prototype that skipped unnecessary regular expression
searches and reduced temporary allocations cut elapsed time by **26.8%**
for three Git translation catalogs. It also cut cumulative heap allocation
by **50.6%** per catalog. All 18 catalogs in the test repository produced
identical diagnostics and exit codes before and after the changes.

These results describe temporary Go overlays on commit `a5ce933`. The
baseline source does not include the optimizations. PGO was disabled
throughout the experiment.

## Results

| Build | Median elapsed time | Paired time reduction | Median CPU time | Mean allocation per catalog |
| --- | ---: | ---: | ---: | ---: |
| Baseline | 742.46 ms | — | 754.09 ms | 57.3 MiB |
| Regex prefilters only | 585.71 ms | 21.9% | 592.66 ms | 54.3 MiB |
| Allocation changes only | 698.82 ms | 4.9% | 700.07 ms | 31.3 MiB |
| Both changes | 542.33 ms | 26.8% | 538.60 ms | 28.3 MiB |

Times cover a single invocation checking all three catalogs. The paired
reduction is the median of the percentage reductions within each round.
For the combined build, the 95% bootstrap interval was 26.1% to 28.3%.
The interval describes variation across runs on this machine.

Separate single-catalog runs measured an average of 636,369 heap
allocations in the baseline and 334,171 in the combined build, a 47.5%
reduction. Garbage collections fell from 12–13 to 8 per invocation.
Cumulative allocation measures bytes allocated over the run. Peak
resident memory was not measured. The combined binary grew by 80 bytes.

## CPU hotspots and regex prefilters

The baseline CPU profile attributed 60.0% of samples to the
`checkTyposInPo` call tree. The regular expression engine's
`matches.func1` call tree accounted for 43.0% of all samples. Cumulative
percentages include callees, so overlapping rows must not be added.

| Call tree | Baseline CPU share | Prototype change |
| --- | ---: | --- |
| [FindKeepWordRanges](../dict/global.go) | 15.0% | Skip the search when the text contains none of `$._-%/`. |
| [mappedText.replace](../util/check-po-origin.go) | 10.3% | Defer the parent copy until a replacement occurs. |
| [functionExamples](../util/check-po-function.go) | 7.1% | Require `()` in the source before collecting function names. |
| [dynamicConfigFields](../util/check-po-dynamic-config.go) | 4.2% | Require `.%` in the source for a formatted subsection. |
| [refspecExamples](../util/check-po-refspec.go) | 3.1% | Require `:` in the source mapping. |
| [inlineAssignments](../util/check-po-inline.go) | 2.4% | Require `=` in the source assignment. |

The field checks rely on syntax in the source to establish what the
translation must preserve. For example, a source without `()` cannot
establish an empty function call. A translation that drops the parentheses
can still be wrong. Apply that prefilter only to the source, then run
the existing matcher on both sides. The keep-word prefilter applies to
each text independently because every alternative in the current pattern
requires at least one of the listed characters.

These guards must stay in sync with the [literal rules](check-po-typos.md).
When extending a pattern, test that the new syntax passes its guard and
that a translation missing the required punctuation still produces the
expected diagnostic.

## Allocation hotspots

The following values are direct allocations from sampled `alloc_space`
profiles summed over three single-catalog runs. They differ from the
per-catalog averages above, which use runtime counters.

| Function | Baseline | Combined build |
| --- | ---: | ---: |
| `entryKey` | 38.36 MiB | 5.31 MiB |
| `filterObsolete` | 36.15 MiB | Outside the top 12 |
| `mappedText.replace` | 9.96 MiB | 1.82 MiB |
| `parsePoEntries` | 18.39 MiB | 17.87 MiB |

### Compute each comparison key once

[CompareGettextEntriesWithDeleted](../util/compare.go) constructs two
keys on every sort comparison. Each key concatenates the context, singular
message ID and plural message ID with NUL separators. Sorting alone
accounted for about 34 MiB of key construction in the baseline.

The prototype built a preallocated slice of key and entry-pointer pairs
for each input, skipping obsolete entries. It sorted the pairs and reused
their keys in the merge step. This reduces key construction to once per
active entry and preserves the input order in the original slices.

### Avoid copying entries just to traverse them

[POT completeness and order checks](../util/check-po-pot.go) repeatedly
copied active entries into growing slices. The prototype iterated over
the original slices, skipped obsolete entries in place and sized lookup
maps from the input lengths. The comparison path used the key and pointer
pairs described above. Any remaining filtered copy could reserve capacity
up front.

### Allocate origin metadata only on a match

[mappedText.replace](../util/check-po-origin.go) returns a pointer to its
value receiver as the parent of the transformed text. The allocation
profile attributed about 8 MiB to the receiver even though many calls
returned without a match. The prototype copied the receiver into a local
`parent` only after finding a match and stored `&parent` in the result.
This preserves the origin chain used to locate diagnostics.

## Measurement and validation

The experiment used Go 1.27.4, macOS arm64 and `CGO_ENABLED=0`. All timed
builds used `-pgo=off -trimpath`, linker flags `-s -w` and the same
injected version. The test repository at `2b0798f` contains files from
Git 2.36.0. Run the workload from `test/test-repository` with `HELPER`
pointing to the binary under test.

```sh
"$HELPER" check-po --pot-file po/git.pot --report-typos warn \
    --no-check-filter po/de.po po/tr.po po/zh_CN.po
```

- **Timing.** Run two warm-up rounds and 20 measured rounds. Rotate the
  four builds and reverse their order every four rounds. Discard stdout
  and stderr during timing. Measure elapsed time and child-process user
  plus system CPU time. Resample the 20 paired reductions 3,000 times
  for the percentile interval.
- **Profiling.** Use separate instrumented binaries. Start and stop
  `runtime/pprof` CPU profiling around `cmd.Execute` and merge ten runs
  per configuration. For allocation profiles, run one catalog per
  process with `runtime.MemProfileRate = 16384`. Read `TotalAlloc`,
  `Mallocs` and `NumGC` before forcing GC to flush allocation samples.
  Inspect both `go tool pprof -alloc_space` and `-alloc_objects`.
- **Correctness.** The combined overlay passed the `util` and `dict`
  unit tests. For each of the 18 PO files, compare the exit status,
  stdout and stderr byte for byte against the baseline. Five catalogs
  passed and 13 reported existing failures in both builds.

The overlays were experimental and are not part of the repository.
The measurements exclude Git filter checks. Linux performance, the
full integration suite and the frozen typo corpus remain unverified
for these prototypes.

## Recommended next steps

1. Implement the regex guards first. They produced the largest measured
   time saving. Add regression tests for missing punctuation and replay
   the [frozen corpus](../test/typo-eval/reviews/remaining-results.md#reproduce)
   before adopting the changes.
2. Apply the allocation changes separately. Check duplicate keys,
   obsolete entries, plural forms, entry order and diagnostic spans.
   Run the complete test suite and repeat the benchmark on Linux.
3. Investigate duplicate parsing. [CheckPoFileWithPrompt](../util/check-po.go)
   parses the PO before [CheckWithPotFile](../util/check-po-pot.go)
   reads it again through [LoadFileToGettextJSON](../util/gettext_json.go).
   After the combined changes, the parser call tree accounted for 53.2%
   of sampled allocated bytes. Measure reuse of the parsed PO, reuse of
   a shared POT within one invocation and a fast path for strings without
   backslashes in [poUnescape](../util/gettext.go).
4. Profile the keep-word pattern separately before rewriting it.
   Its cumulative CPU samples fell only from 0.86 s to 0.81 s across
   ten runs, leaving it at 20.6% of the smaller CPU profile. A replacement
   must preserve match precedence, non-overlapping ranges and byte offsets.
