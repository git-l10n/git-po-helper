# Checking literals in Git translations

`git-po-helper check-po --report-typos=error po/fr.po` compares each
translation with its source for patterns that should survive translation.
Use `warn` to report mismatches without failing the command on that basis,
or `none` to disable this check. The default is `error` for local runs and
`warn` in recognized GitHub Actions runs.

Preserve the spelling, case, and syntax of text Git interprets. Translate
the explanation around it. For example, in the instruction to run
`git am --show-current-patch=diff`, preserve the command, option, and
literal value `diff`. In `checkout.defaultRemote=origin`, preserve both the
configuration key and the example remote name `origin`. The explanation
can still tell readers to substitute their own remote name. A metavar
such as `<branch>` can be translated while retaining the syntax required
by the surrounding expression and the locale's conventions.

## Default checks

The pattern check applies to PO files whose project name is Git. It
skips the header, obsolete entries, and empty translations. For normal
plural entries it compares the first translation with `msgid` and
subsequent translations with `msgid_plural`. The checker pairs source
and translated examples and compares the fields for which a rule has
enough evidence. The following checks run through both `check-po` and
`check-commits` under the selected report mode.

| Context | Compared fields | Accepted variation |
| --- | --- | --- |
| Inline configuration and `git config` commands | The key and its literal value in supported assignments and command forms, including `checkout.defaultRemote=origin` and `git config pull.ff only`. | Reorder intact examples or translate the surrounding mention of an origin. |
| Long options | The value of `--show-current-patch`, `--recurse-submodules`, and supported blob filters. | Translate a limit metavar according to locale conventions. A fixed limit such as `10` retains its value. |
| Pathspecs | Root selector `:/` in a restore example and the magic keyword in `pathspec magic 'prefix'`. | Translate ordinary prose containing “prefix” and change quotation style. |
| Git paths and transports | Known filenames and fixed path components, including `.gitattributes`, `.git/shallow` and `.git/objects/info/alternates`, and transport schemes such as `git://`. | Translate a directory metavar, example host or repository name. |
| Interactive rebase help | Short aliases and instruction names in the table, including `p, pick`. | Translate operands and descriptions or move whole rows. |
| Environment and shell variables | Documented names and simple expansion boundaries. | `$name` and `${name}` may be equivalent on their own. Removing braces from `${name}suffix` changes the expanded name. |
| Git commands and actions | Command words in usage lines and identifiable examples, including `add` in `git worktree add --orphan`. | Reorder intact commands, translate surrounding prose and use localized quotation marks. |
| Short options and separators | Standalone flags in a paired command, including `-e` in `git cat-file -e`, the `--` separator and its optional brackets. | Translate operands and use a path beginning with a hyphen after `--`. |
| Refs and revisions | Fixed namespaces, pseudorefs and supported revision operators, including the type in `HEAD^{tree}` and the parent in `HEAD^`. | Translate a remote-name metavar and the word “tree” in prose. |
| Dynamic configuration keys | Fixed segments and the identity of the printf argument in keys such as `remote.%s.followRemoteHEAD`. | Use positional arguments when rearranging an example while preserving which argument fills the subsection. |
| Refspecs | The colon in paired mappings such as `git push %s HEAD:%s`. | Reorder intact examples and localize dynamic destination names. |
| Standalone Git command synopses | The separator in the two-tip `git range-diff` form, the pipe between two identifiable Git commands, and the leading required operand in a repeated pair such as `<commit> <commit>...`. | Localize operand names within bracketed groups, adjust whitespace around a pipe, or use a typographic ellipsis for operand repetition. The three dots *between* revision endpoints are literal. |
| Function calls | The identifier in a paired call and empty parentheses when the source shows a standalone call, a backticked call, or a diagnostic such as `parse_one_signature() returned`. | Insert horizontal whitespace before or inside the empty parentheses or refer to a function by name in explanatory prose. |
| Software versions (`literal.version`) | The three-part release number in a requirement such as `cURL < 7.22.0` or `Git version 2.40.0`. | Move the number or express the comparison in words. Keep all three components. |
| Manual pages (`literal.manpage`) | The name and section in references such as `grep(1)`, `git(1)` and `git-pull(1)`. | Reorder references or add spaces or tabs before the opening parenthesis, as in `git-pull (1)`. |

Both checks work without a template or an earlier translation. An empty
`Found` value means the checker could not find the expected literal in a
nonempty translation. Review the whole sentence for omissions. For example,
restoring `grep(1)` alone may still leave out a qualification about the build.

Version checks require a single three-part number following Git or cURL
in the source. Multiple numbers on either side are ambiguous and skipped.
The check does not verify the direction of a translated comparison.
Manual references require compact source notation and a one-digit section
from 1 to 9. The checker matches intact references first, then compares
unique pairs that share a name or section. Ambiguous substitutions are
skipped. See the [release catalog review](../test/typo-eval/reviews/version-manpage.md).

The evaluation uses Git **v2.56.0** (commit
`a018953688f1b10bddf91bff8747068f5f4746a4`), its tracked translations
and command list, and the 6,471 source entries in its generated `po/git.pot`.
The default checker catches all 36 previously confirmed field-level
misses, including 12 original translation errors. All 101 valid controls
still pass. Six fields remain pending. The
[evaluation report](../test/typo-eval/reviews/remaining-results.md)
lists the field transitions and whole-catalog differences.
[Git format atoms](../test/typo-eval/reviews/format-atom.md) remain an
offline rule because two Bulgarian mutations produce overlapping findings.

A follow-up check against v2.56.0 found a Swedish usage line that
translated `<old-tip>...<new-tip>` as `<gammal-bas>..<ny-ända>`. The
range separator is now checked. Regression cases also cover a pipe
changed to `&&` or omitted, a required operand lost from the
`git merge-base` synopsis, and an unclosed `parse_one_signature(` before
translated diagnostic text. The synopsis rules require a complete,
recognizable command form. Shell operators embedded in prose or nested
expressions require separate evidence.

In `Use --value=<pattern>, then retry`, a translation may put a localized
comma after the same option and continue the sentence. The checker uses
the source clause and the unique option occurrence on each side to
identify the punctuation. Quoted values and commas within an option
remain subject to literal comparison.

A standalone command synopsis also preserves bracketed long option names,
including optional negation. The checker accepts reordered groups and an
explicit positive/negative alternative. Where two sides share an option,
joining its separate metavar to its name changes the command. For
`bisect`, `sparse-checkout` and `history --update-refs`, fixed alternatives
are compared within their group and metavariables may be translated.
The action in `git refs exists` or `git bisect start` and the uppercase
leaf in a quoted `%s/HEAD` reference are literal. A localized sentence
ending in an unquoted option metavar may add a full stop.

The [active-catalog audit](../test/typo-eval/reviews/active-catalogs-v2.56.0.md#remediation-plan)
records the release cases, comparison controls and replay results.

### Underlying token checks

The original matcher compares sets of normalized tokens and also runs on
fields that a contextual rule cannot confidently claim. Its standalone
coverage is summarized below. A token-set match can miss an argument swap
or a change in occurrence count.

Under Git policy, an otherwise unchanged hostname interrupted by U+200B
gets a [Unicode warning](check-diagnostics.md#unicode-and-terminal-controls).
The spelling comparison rejoins the name only when it matches a complete
source token. Different spellings still undergo the normal comparison.
The configuration name list in `util/check-po-config-names.go` comes from
the same pinned Git tree as the command list. Regenerate both with
`python3 util/generate-command-names.py "$GIT_SRC"`.

| Category | Token coverage and limits |
| --- | --- |
| Git configuration keys | Dotted sequences of ASCII letters, such as `color.ui`, `pull.ff`, and `checkout.defaultRemote`. The comparison is case-sensitive. Candidates with fewer than six letters are ignored to avoid abbreviations such as `p.e.`. Values after `=` or a space are not tied to the key. Subsections containing punctuation, numbers, or placeholders can be matched only in fragments. |
| Shell variables | `$PATH`, `$branch`, and forms such as `${branch}`. The two spellings are normalized to the same token. The check does not parse shell expansions or enforce where each variable appears. |
| Variable, function, and environment names | An underscore-based ASCII heuristic catches names such as `lazy_name`, `parse_one_signature`, and `GIT_ATTR_SOURCE`. It checks the identifier itself, so removing the parentheses from `parse_one_signature()` is missed. Names without underscores, including bare `HEAD`, are outside this heuristic. |
| Git command names | Matches forms such as `git-cat-file`, `git cat-file`, and `bisect--helper`. Single-word subcommands such as `git am` and `git switch`, and action words such as `add` in `git worktree add`, have no general command check. |
| Options and values | Long options such as `--abort` and simple values such as `--show-current-patch=diff` or `--source=<branch>` are matched. The generic value pattern stops at punctuation such as hyphens and colons. Structured assignments such as `--filter=blob:limit=<n>` have a dedicated rule, including a check for attached colon suffixes inside recognized quotes. A colon after a bare blob-filter value is treated as a possible prose separator. Short options have no general check. |
| Format fields | Matches the doubled-percent field form used in messages such as `%%(color:<color>)`. Locale rules can normalize field arguments. C format-string validation is a separate `msgfmt` check. |
| References | Checks `refs/` paths such as `refs/remotes/<name>/HEAD` and `refs/{heads,tags}/`. Standalone pseudorefs, revision expressions, and refspecs outside this form have no general check. |

The rules normalize angle-bracket and bracketed text, printf argument
positions, and a few abbreviations before extracting tokens. Locale
rules accommodate known translation conventions, including Bulgarian
`--filter=blob:limit=БРОЙ` when the source uses a limit metavar.
The separate `--check-initial-letter-case` option adds a diagnostic
for differing initial ASCII letter case and uses the same report mode.
The rules and comparison are implemented in
[`dict/global.go`](../dict/global.go),
[`dict/smudge.go`](../dict/smudge.go), and
[`util/check-po-typos.go`](../util/check-po-typos.go).

## Gaps recorded before the refactor

The examples below come from Git's translation template, `po/git.pot`, which
contained 6,552 non-header source entries in the historical pre-refactor survey. The source
snippets are searchable anchors. PO continuation lines were joined
before selecting the examples. To verify each mutation, a temporary
Git-project `fr.po` contained the original `msgid` and a copy as
`msgstr` with only the indicated literal changed. The check was run as
`git-po-helper --pot-file=no check-po --no-check-filter --report-typos=error <path-to-fr.po>`.
The table records the original checker's results. The default checks
above and the linked evaluation describe which gaps have since closed.

| Source example | Mutation and result | Candidate rule |
| --- | --- | --- |
| `git am --show-current-patch=diff` | `diff` → `diffusion` is reported. `git am` → `git appliquer` passes. | Keep the existing option-value regression. Recognize `am` in a command context. |
| `checkout.defaultRemote=origin` | `origin` → `origine` passes. | Compare the assigned value with its key when the source gives a literal assignment. Preserve the identifier `origin` in this example, without treating every occurrence of the word as syntax. |
| `git config pull.ff only` and `git config fetch.showForcedUpdates true` | `only` → `seulement` and `true` → `vrai` pass. A mutation of `pull.ff` itself is reported. | Parse the key/value pair in Git configuration commands. Apply the same idea to `git config set` while leaving prose comments and metavariables translatable. |
| `remote.%s.followRemoteHEAD` | Changing `remote.%s.` to `distant.%s.` passes. Changing the fixed suffix can be reported as a fragment such as `s.followDistantHEAD`. | Treat the dotted key template as a unit, with a format placeholder in the subsection and fixed text on either side. |
| `git push --recurse-submodules=on-demand` | `on-demand` → `on-demnad` passes. A change to `a-la-demande` is reported only as a difference between the partial values `on` and `a`. | Compare the complete value for this option. Recognize punctuation only where the option grammar admits it. |
| `git switch -c <new-branch-name>`, `git worktree add --orphan`, and `git cat-file (-e \| -p \| -t \| -s)` | `switch` → `bascule`, `add` → `ajouter`, and `-e` → `-z` pass. | Recognize command paths and short options in usage lines or clearly delimited examples, with the recognized command or action providing context. |
| `Could not parse HEAD^{tree}` and `git restore --source=HEAD :/` | `HEAD^{tree}` → `HEAD^{arbre}` and `:/` → `:` pass. | Match known pseudorefs and the fixed parts of revision expressions or pathspecs in contexts where Git interprets them. |
| `.gitattributes` and `.git/objects/info/alternates` | `.gitattributes` → `.gitattributs` and `.git/objects/info/alternates` → `.git/objets/info/alternatives` pass. | Protect known Git filenames and fixed path components, with room for translated metavariables in paths such as `<directory>/.git/`. |
| `pathspec magic 'prefix'` | `prefix` → `préfixe` passes. | Check named pathspec magic in explicit syntax or diagnostics that identify it as such. |
| `p, pick <commit> = use commit` | `pick` → `choisir` passes. | Preserve the short and long rebase todo commands before `=`; translate the explanation after it. |
| `parse_one_signature() returned unknown hash algo` | Misspelling `parse_one_signature` is reported. Removing `()` passes. | Distinguish a source function-call literal from a bare identifier if preserving the call notation is required. |
| `newline is forbidden in git:// hosts and repo paths` | `git://` → `gitx://` passes. | Recognize Git transport scheme literals. Example hosts and URLs need their own policy rather than a blanket rule for all dotted strings. |

## Boundaries for future rules

- Start with complete configuration assignments and known option values.
  Preserve the association between each key and value. Comparing a set
  of values alone would miss swapping `true` and `false` between the
  `pull.rebase` examples in the same message.
- Require evidence from the source context before protecting an ordinary
  word such as `origin`, `only`, `add`, or `prefix`. An assignment, usage
  line, or delimited command gives stronger evidence than the word alone.
  Keep command syntax distinct from prose surrounding the example.
- For each new rule test an unchanged literal, a translated explanation
  or metavar, a typo within the literal, and an unrelated lookalike.
  Include punctuation and quotes where they affect boundaries. Keep
  locale exceptions local, and leave placeholder positions and types to
  format validation when that is the relevant check.

## Comparing literals in context

A successful translation can change every word around a command and move
the command to another sentence. It should still give the reader the same
command to run. The rule families derive expectations from each source
entry and compare the relationships between literals in the translation.

### Derive expectations from the source

1. Retain the original source and translated strings and their byte
   offsets. Recognize command examples, usage lines, assignments, format
   fields, and prose before applying replacements. For example, brackets
   in `[--source=<branch>]` mark optional syntax. Replacing the entire
   bracketed span would hide both the option and its argument.
2. Let each rule emit an expectation with a stable rule ID, source span,
   enclosing example, literal kind, spelling, and argument role. For
   `git am --show-current-patch=diff`, record the command path `git am`,
   the option owned by that command, and the literal `diff` owned by that
   option. For `checkout.defaultRemote=origin`, bind `origin` to the
   configuration key. A metavar occupies a slot with a translatable name.
3. Find candidate examples in the translation using surviving anchors
   such as `git`, an option, a configuration key, or a usage-line shape.
   Accept changed quotation marks and sentence order. Read the actual
   spelling at an expected position even when it is unknown: a parser
   accepting only valid commands would discard the evidence in
   `git appliquer --show-current-patch=diff`.
4. Pair exact examples first, consuming each match once. For the
   remaining examples, compare those sharing an anchor and report a
   substitution only when the pairing is unambiguous. Report a missing
   field when its absence is established. Ambiguous counterparts retain
   the token checks on both sides. Compare
   occurrence counts within copyable commands. In running prose,
   repetition alone is weak evidence because translators can paraphrase.

For example, swapping the values in `git config pull.rebase true` and
`git config pull.ff only` preserves every word in the entry. Comparing
the two key/value pairs identifies both errors. Reordering the two intact
examples passes. Pairing by line number would reject that valid edit.

### Rules and their boundaries

| Context | Rule design | Legitimate variation to exercise |
| --- | --- | --- |
| Commands and usage | Recognize Git command paths and actions, short and long options, option arguments, and the standalone `--` separator. Give a command-specific rule ownership of structured values such as `blob:limit=<n>`. | Translate metavars, surrounding instructions, and usage labels. Recognize short flags inside command syntax; ordinary hyphenated prose supplies little evidence. |
| Configuration | Parse inline assignments and command forms including `git -c key=value` and `git config set key value`. Retain fixed key segments, embedded placeholders, and literal values as related fields. | In `remote.%s.followRemoteHEAD`, preserve the format slot. In a command followed by a shell comment, translate the comment. Scope example names such as `origin` to the assignment. |
| Variables, identifiers, and functions | Identify shell expansions, known environment names and code identifiers. Check call syntax when the source presents a literal call. | Keep the existing equivalence of `$name` and `${name}` for standalone tokens. In shell examples inspect the following character: changing `${name}suffix` to `$namesuffix` changes the variable. |
| Revisions, refs, pathspecs, and paths | Recognize pseudorefs, revision operators, refspec separators, pathspec magic, fixed Git filenames and transport schemes. Compare fixed components around dynamic slots. | A branch metavar or user-supplied directory can change spelling. Match `tree` inside `HEAD^{tree}` without protecting the word throughout the message. |
| Mini-languages and format fields | Give rebase todo instructions and Git format atoms their own small grammars. Preserve the opcode or atom, delimiters and fixed arguments. Consult PO format flags and leave printf compatibility to the existing format check. | Translate the explanation in `p, pick <commit> = use commit`, metavar names, and prose surrounding format fields. Permit valid positional printf reordering. |
| Whole-message meaning | Flag for human review a changed quantity, polarity, or association between a command and its explanation when syntax alone cannot establish equivalence. Start with annotated examples before enabling such rules. | Localized numbers, idioms, plural forms, and moved clauses require language-specific evidence. A changed word or word order alone cannot establish a mistranslation. |

Each rule claims the source and translated byte ranges of the fields it
actually compared. A proven omission claims only the source field.
The underlying matcher tracks normalized words back to the original
UTF-8 bytes on each side. A legacy finding is suppressed when the
compared fields explain the same error at every relevant occurrence.
Uncertain mappings retain the legacy finding for review. Quote marks provide boundaries when paired with
an identifiable literal. For a bare blob filter followed by a colon,
retain the existing prose boundary. Apply locale equivalences only to
the typed slot they describe: Bulgarian `БРОЙ` can fill a source limit
metavar, while a literal limit of `10` must still compare as `10`.

### Rollout and regression checks

- PO traversal and reporting use `util/check-po-typos.go`. Field rules
  evaluate the source, translation, locale and relevant PO flags. The
  grammar recognizers live in `util/` and language-specific equivalences
  live in `dict/`. Findings identify the rule, original spans, and the
  expected and observed literals. For example, a diagnostic can say
  `checkout.defaultRemote: expected value "origin", found "origine"`.
- First wrap the existing set comparison and capture its diagnostics as
  a baseline. Introduce assignment and command rules for the verified
  examples above, then add revision, path and mini-language rules
  independently. Keep the existing matcher on unclaimed text. Compare
  both implementations offline before each rule takes ownership of a
  span, including cases where only one side parses successfully.
- For each rule, run a table of source, translation, locale, expected
  finding and span through unit tests. Include omission, addition,
  substitution, swapped values, a faithful translation, reordered
  examples, and an ambiguous lookalike. Exercise multiline and plural
  entries through the CLI and verify `none`, `warn`, and `error`.
- Replay old and new checkers over the same revision of available
  `po/*.po` catalogs. Review new **and removed** findings by rule and
  locale. Record confirmed errors, false alarms, and unresolved cases
  separately. Measure missed mutations on a labeled fixture set;
  unchanged English strings alone cannot measure false alarms on
  translations. Preserve each confirmed regression as a test case.
- Enable each qualified family in a separate commit. Reverting that
  commit restores its previous default. Offline candidates have their
  own build tags and reproduction commands in the qualification reports.
  The [semantic labels](../test/typo-eval/semantic/README.md) are
  evaluated separately and have no effect on the CLI.
