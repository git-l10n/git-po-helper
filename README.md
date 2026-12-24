[![CI](https://github.com/git-l10n/git-po-helper/actions/workflows/main.yml/badge.svg)](https://github.com/git-l10n/git-po-helper/actions/workflows/main.yml)

**A helper program for Git localization (l10n) contributions**

## Overview

`git-po-helper` serves two main purposes:

1. **Quality checking** — Check conventions for Git l10n contributions. Pull requests to [git-l10n/git-po](https://github.com/git-l10n/git-po) must comply with file location, commit log format, PO syntax, and other rules. This tool automates these checks for coordinators and contributors.

2. **AI-assisted translation** — Integrate AI code agents (Claude, Gemini, Codex, OpenCode, etc.) to automate localization tasks: update POT templates, update PO files, translate new entries, and review translations. See [docs/agent-commands.md](docs/agent-commands.md) for configuration and usage.

## Conventions

`git-po-helper` is a helper program for git l10n coordinator and git l10n
contributors to check conventions for git l10n contributions. Pull request to
[git-l10n/git-po](https://github.com/git-l10n/git-po) must comply with the
following conventions.

* Keep changes under `po/`. The only file allowed outside this directory
  is `.github/workflows/l10n.yml`.

  - Changes to the `git-gui/po` and `gitk-git/po` directories belong to the
    sub-projects "git-gui" and "gitk", which have their own workflows. Please
    DO NOT send pull requests for these projects here. See
    [Documentation/SubmittingPatches](https://github.com/git/git/blob/v2.31.0/Documentation/SubmittingPatches#L387-L393).

* Write a decent commit log for every l10n commit:

  - Start a non-merge commit subject with `l10n:` followed by an ASCII
    space. If the commit changes only `.github/workflows/l10n.yml`, you
    may also use `ci:` followed by an ASCII space. Both prefixes are
    case-sensitive. Merge subjects must start with `Merge `.

    For a workflow-only change, either `ci: adjust translation checks`
    or `l10n: adjust translation checks` is valid. If the same commit
    also updates `po/README.md`, use a subject such as
    `l10n: update checks and contributor guidance`.

    For more examples, run `git log --no-merges -- po/`.

  - Do not use non-ASCII characters in the subject of a commit.

  - For non-merge commits, keep the subject within 50 columns. Subjects
    and body lines over 72 columns fail the check. Merge commits skip
    both length checks because Git may include long branch names and
    commit subjects in the generated message.

  - Like other git commits, add a "Signed-off-by:" signature in the trailer of the commit log.

    Add a "Signed-off-by:" signature automatically by running `git commit -s`.

    Every `Signed-off-by` needs a nonempty name and one address such as
    `Alice <alice@example.com>`. Only whitespace may follow the address.
    Each group of identical sign-off lines triggers one warning.
    Missing, malformed or no-reply addresses cause an ERROR here and in the
    author and committer fields. Other `*-by` trailers such as `Reviewed-by`
    and `Co-authored-by` get a WARNING for the same problem. Checks ignore
    tag case, but at least one exact `Signed-off-by: ` prefix is required.
    In the final trailer block, `Reviewed-by: Alice` only warns. With a
    canonical sign-off present, `Reviewed-by:` without a separating space
    also causes a formatting ERROR. A lowercase `signed-off-by` still
    gets the full email check even when another sign-off is valid.

    Use one address in angle brackets with no spaces, one `@`, a nonempty
    local part and at least two nonempty domain labels. The offline check
    rejects `noreply` and `no-reply` anywhere in the address regardless of
    case. It cannot verify delivery. GitHub privacy settings or local Git
    configuration can produce addresses like `alice@users.noreply.github.com`
    or `123+alice@users.noreply.github.com`. A committer of
    `GitHub <noreply@github.com>` may mean GitHub committed on your behalf.
    Commit locally and preserve the original author when applying others’ work.

    Inspect your settings with `git config --show-origin --get user.email`.
    Set `git config user.email "you@example.com"` in this repository for
    future commits. If you authored and committed the latest change yourself,
    verify your identity and staged changes before using
    `git commit --amend --reset-author --no-edit`. For earlier commits,
    use `edit` in an interactive rebase and check the sign-offs.

    Use an address you can publish and receive mail at. Edit existing
    trailers in the commit message with `git commit --amend` for the latest
    commit. Changing `user.email` or using `--no-edit` leaves them unchanged.
    Ask other signers to confirm any corrections to their addresses.

  - Do not skew your clock to ensure accurate commit datetime.

* Squash trivial commits so that the pull request for each git l10n update
  window contains a clear and small number of commits.

  `check-commits` counts checked non-merge commits separately for each
  author and each `.po` file directly under `po/`. It uses Git mailmap
  identities and author dates. Additions, edits and deletions count.
  A rename counts as a deletion and an addition on the respective paths.
  Only commits in the checked range count, subject to the commit limit.

  By default, two commits in any rolling 30-day window trigger a warning.
  Three or more fail the check (exit status 1). Set `--commit-window` to
  a positive integer followed by `d` (days) or `m` (30-day months).
  For example, `git po-helper check-commits --commit-window=2m main..HEAD`
  uses the same window as `--commit-window=60d`. Commits exactly one
  window apart never count together.

  Windows sharing commits produce one report listing each commit once.
  The peak count in a single window determines severity. For example,
  edits on January 1, 16 and 31 at the same UTC time produce one warning
  with three IDs and a peak of two under `30d`. With `60d`, all three
  fit in one window and the check fails.

  The count alone cannot tell whether a change is trivial. Follow the
  [Git translation guidelines](https://github.com/git/git/blob/master/po/README.md)
  and decide which updates need independent review or rollback. In
  `git rebase -i <base>`, keep the first related commit and mark later
  trivial updates as `squash` or `fixup`. Check each target carefully to
  keep other authors’ commits separate. Summarize the main changes.

  `check-commits` also uses Git's mailmap to compare the author and
  committer. If they still differ, the warning shows both original
  identities. Outside the PR checks below, Git uses the current
  repository's mapping sources, including `mailmap.file` and
  `mailmap.blob`, for the entire range.
  A single `git log` call resolves identities with `%aN`, `%aE`, `%cN` and
  `%cE`. If a malformed message prevents Git from converting a commit to
  UTF-8, its names may fail to match the mailmap. If the lookup fails or
  returns incomplete results, the entire range uses the original identities.
  Use `--no-use-mailmap` to compare and group by the original identities.
  Email, trailer syntax and signature checks always use the original commit.

  For complete two-dot ranges on `pull_request` and `pull_request_target`,
  the default Git policy compares all valid signers of each non-merge
  commit with its author and committer. One signer matching the author's
  name and email is enough. A match only with the committer warns about
  possible forwarding. If only the email matches, the checker suggests
  checking for an alias. If no name and email pair matches and all
  emails differ, `signoff.review` requires manual review (exit 1).
  These comparisons cannot authenticate a signer.

  These PR checks use only the base commit's `.mailmap` for signers,
  authors, committers and author grouping. Without that file or with
  `--no-use-mailmap`, comparisons use original identities. A failed
  mapping warns once and leaves unmatched signers unclassified.

* Check the "XX.po" file using the `msgfmt` command to make sure it has correct
  syntax.

* All translatable strings are present in your "po/XX.po". You can download
  the latest pot file from:

	https://github.com/git-l10n/pot-changes/raw/pot/main/po/git.pot

* Remove file-locations from your "po/XX.po" before submitting it to your
  commit. See the [Updating a "XX.po" file] section for reference in
  "po/README.md" of the Git repository.


To contribute for a new l10n language, contributor should follow additional
conventions:

* Initialize proper filename of the "XX.po" file conforming to iso-639 and
  iso-3166.

* Must complete a minimal translation based on the `po/git-core.pot` template.
  Using the following command to initialize the minimal `po/XX.po` file:

        make po-init PO_FILE="po/XX.po"

* Add a new entry in the `po/TEAMS` file with proper format.


## Prerequisites

Building `git-po-helper` from source requires [Go](https://go.dev/dl/)
1.26.0 or later. Prebuilt binaries run without a Go installation.

We support the two most recent stable Go releases and review the minimum
version after each major release, following the
[Go release policy](https://go.dev/doc/devel/release#policy).

Additional prerequisites needed by `git-po-helper`:

* git
* gettext
* gpg, which is used to verify commit with gpg signature.

On Linux and macOS, `make build` disables cgo by default. Linux binaries
are statically linked. macOS arm64 releases target macOS 13 Ventura and
use system libraries. Go's internal linker selects the minimum macOS
version supported by the toolchain. The release workflow checks the
minimum version recorded in the binary.

External tools such as Git and gettext are still needed.
Commit encoding checks use Go's `golang.org/x/text/encoding` package.
The integration tests use the `iconv` command to generate GBK fixtures.


### Additional PO format checks

By default, `check-po`, `check-commits` and `update` supplement native
`msgfmt` checks with checks for header and encoding problems, mismatched
newlines, plural forms and C, Perl and shell format arguments. For
example, a tool that ignores `#= c-format` can accept a translation
that changes `%s` to `%d`. The Go checker catches this mismatch.
Trusted Git comparisons also check format declarations and arguments against
matching entries in the trusted POT, even if the PO drops a flag.

Each format diagnostic shows the entry start line and its sources
(`Go`, `msgfmt` or `POT`). A version label such as `gettext <= 0.23`
appears only when a subset of the project's tested versions is affected.
Use `-v` for rule identifiers, the affected tested versions and original
messages from merged `msgfmt` diagnostics.

To skip these additional checks for one invocation, use the command-line
option alone or with `=true`. Explicit `=false` keeps them enabled.

```sh
git po-helper check-po --no-go-format-check po/fr.po
git po-helper check-commits --no-go-format-check base..head
git po-helper update --no-go-format-check --pot-file=po/git.pot po/fr.po po/de.po
```

Native checks, existing project rules and POT coverage checks still
apply. In particular, Git header and UTF-8 checks remain enabled.
`--pot-file=no` skips template comparison independently of Go checks.
Strict `check-po --policy=git-l10n` still requires a POT
path and cannot be combined with `--core`. The format option applies
to both the full PO and core copy, and to history and final PO checks.

`update` processes files in order and validates each after replacement.
The first failure returns 2 and leaves later files untouched. Earlier
updates remain in place. If validation fails, the current file also
stays updated. Review it before retrying, even with Go checks disabled.

#### Migrating projects that use message contexts

Generic PO checks now assume gettext 0.14 when a project has no minimum
version, including unknown projects and projects with only a POT setting.
Previously these projects skipped the compatibility check, so a local
`msgfmt` that understood `msgctxt` could accept the file.

If your project requires gettext 0.15 or newer, set its actual minimum
in `.git-po-helper.yaml`. For a PO with `Project-Id-Version: Demo 1.0`,
the following setting permits `msgctxt`, previous contexts (`#| msgctxt`)
and obsolete contexts (`#~ msgctxt`).

```yaml
projects:
  Demo:
    min_gettext_version: "0.15"
```

Use at least `"0.16"` for obsolete previous strings (`#~|`). Quote the
version to preserve every decimal component. An invalid nonempty version
causes exit 2. The default 0.14 uses evidence starting at 0.14.4.
An unverified minimum such as 0.24 produces one warning per invocation
and selects only measured versions at or above that minimum.

For a one-off check, `git po-helper check-po --no-go-format-check po/fr.po`
restores the previous behavior. A project with no minimum can use
`msgctxt` if the local `msgfmt` accepts it. An explicit `"0.14"` still
rejects it. Neither choice overrides a native failure.

### PO filter and location checks

`check-po` checks syntax, translations and POT coverage in the working-tree
PO. For the location check it reads the stage-0 PO blob and the effective
Git filter attribute from the index. Stage the PO and any intended
`.gitattributes` changes before checking. A missing index entry fails the
location check. The check reads stored bytes directly without running the
clean driver.

`check-commits` reads each PO from the checked commit. For
[complete ranges](#commit-range-coverage), it uses committed attributes
and ignores local overrides.

Every active translation entry must use the same location format.
`gettext-no-location` requires no `#:` comments, and
`gettext-no-line-number` requires file-only references on every active
entry. Empty comments, line numbers and mixed formats fail the check.
The effective filter must match exactly. Missing or unknown filters fail.

| Option | Effect |
| --- | --- |
| `--report-file-locations=error` (default) | Fail on location violations, including in earlier checked commits. |
| `--report-file-locations=warn` | Report location violations as warnings and continue. |
| `--report-file-locations=none` | Check locations, report violations at INFO level and continue. |
| `--no-check-filter` | Skip Git filter attribute lookups and PO location comment checks. |

In a complete range, each commit and the final diff require a supported
filter for catalogs added or modified directly under `po/`, even with
`warn` or `none`. A wrong mode or case collision on `.gitattributes` or
`po/.gitattributes` prevents verification and fails that check.
For unchanged catalogs affected only by attribute edits,
`--report-file-locations` controls the result.

To check translations from before the repository configured filters,
run `git po-helper check-commits --no-check-filter base..head`.
Path and mode rules still apply to `.gitattributes` files.

## Build and install git-po-helper

Compile `git-po-helper` using the following commands:

```
$ git clone https://github.com/git-l10n/git-po-helper.git
$ cd git-po-helper
$ make build
```

Run `make` to list the available targets.

### Local test tiers

Choose one tier from the repository root. Install the Go and
gettext tools used by CI and the pinned Ruff in
`scripts/requirements-dev.txt`. The integration suite prepares a shared
Git fixture on its first run.

| Command | Coverage | Local time budget |
| --- | --- | --- |
| `make test-l1` | Focused Go tests for reports, PO rules and commits, plus offline typo evaluation | 30 s |
| `make test-l2` | Static analysis, all Go unit tests, Python checks and selected Actions integration scripts | 60 s |
| `make test-l3` | All push and pull request checks from [main.yml](.github/workflows/main.yml) with the installed toolchain | 120 s |

Use L1 while editing, L2 before a regular commit and L3 for final
delivery or test infrastructure changes. A passing L3 covers L2 on the
same tree. Committing unchanged content does not require another run.
After a fix, rerun the affected checks. Make rejects combining tiers
or adding individual checks to a tier in the same invocation.

L2 and L3 share a build and run `lint`, `ut`, `py-test` and `gh-it`.
L2 selects PO, replay, commit typo and report visibility scripts.
Override that list with paths relative to `test/`, for example
`make test-l2 COMMIT_TESTS="t0053-commit-identity.sh t0055-commit-paths.sh"`.
The default set and L3 include the offline replay tests through t0039.
L3 always runs the full integration suite with Actions defaults. CI
also exercises the Linux Go version matrix.

For a specific failure, run an individual check. Quote Go regular
expressions and use script names relative to `test/`.

```sh
make ut RUN=Report
make ut RUN='CheckPo|Typo'
make ut RUN=Commit
make it T=t0045-report-visibility.sh
```

`make test` remains the release workflow's local regression entry point
for lint, Go unit tests and local integration tests. For targeted
comparisons, `make gh-ut` and `make gh-it` use Actions defaults.
Run integration suites separately because they share working
directories. Use `make test-typo-eval` for offline replay alone.

Use `make test-bench` to time the three tiers in sequence with Go test
result caching disabled. Compare the `real` times on the same machine
with dependencies, build caches and fixtures prepared. Budgets are
targets, not timeouts. No test is stopped to meet a budget.
Set `TEST_JOBS` to control concurrent make jobs and
`GIT_PROVE_OPTS="--timer --jobs 6"` to tune script concurrency.
On Apple Silicon the tiers default to native arm64 binaries. An
explicit `GOARCH` takes precedence.

The build embeds a version via `VERSION-GEN`, in this order:

1. a `version` file (for release tarballs / zip trees without `.git`)
2. `git describe` when a `vX.Y.Z` tag is available
3. the first `## X.Y.Z` heading in `CHANGELOG.md` (GitHub source zip / no tags)
4. `0.0.0` as a last resort

Install `git-po-helper`:

```
$ cp git-po-helper /usr/local/bin/
```


## Workflows

See [po/README.md](https://github.com/git/git/tree/master/po#readme) of
the Git project.


## Usage of git-po-helper

```
$ git-po-helper -h
Helper for git l10n

Exit status
  0  Success, including warnings
  1  Check violation or unmet assertion or version constraint
  2  Usage, input or execution error (takes precedence over 1)

Usage:
  git-po-helper [flags]
  git-po-helper [command]

Available Commands:
  agent-run     Run agent commands for automation
  agent-test    Test agent commands with multiple runs
  check-commits Check commits for l10n conventions
  check-po      Check Git translations and standalone POT files
  compare       Show changes between two l10n files
  help          Help about any command
  msg-cat       Concatenate and merge PO/POT/JSON files
  msg-select    Extract entries from PO/POT file by index range
  stat          Report statistics for a PO file
  team          Show team leader/members
  update        Update XX.po file
  version       Display the version of git-po-helper

Flags:
  -h, --help              help for git-po-helper
  -q, --quiet count       quiet mode
  -v, --verbose count     verbose mode
      --version           Show version

Use "git-po-helper [command] --help" for more information about a command.
```

Use `--` followed by one or more Git pathspecs to select commits in a
range. For example, `git po-helper check-commits v2.50.0..v2.51.0 -- po/fr.po po/de.po`
checks commits touching either translation. From the `po/` directory,
`git po-helper check-commits -- fr.po` uses the default range
`HEAD@{u}..HEAD`. Quote patterns such as `'po/*.po'` to let Git match them.

To pass options to `git rev-list`, put `--` before the revision arguments.
Use a second `--` before paths. For example:

```sh
git po-helper check-commits -- -1 HEAD
git po-helper check-commits -- --all -- po/fr.po
```

With just a leading `--`, the first argument determines how the whole
list is interpreted. A leading dash selects revision arguments. Otherwise,
an existing path takes precedence over a Git revision or range. If neither
matches, a slash, a `.po` suffix, a wildcard or a leading `:` indicates
a pathspec. Other names go to Git as revisions so it can report typos.
Use `-- po/README --` to select a branch named like a file, or
`-- -- README` to select a deleted file in the default range.

Pathspecs select commits for the original traversal. Each selected
commit is checked in full, including changes to paths such as
`builtin/log.c`. The commit limit and rolling translation windows
apply to the filtered list.

Root commits are compared with the empty tree. A merge is checked for
changes that differ from every parent, including translations written
while resolving conflicts. If `po/TEAMS` differs from any parent,
the helper checks it once and identifies new teams relative to the
first parent. Merges do not count as repeated translation edits.

### Commit range coverage

A single two-dot range without a path filter enables complete coverage.
Examples include `main..HEAD`, abbreviated object IDs, annotated tags
and the default `HEAD@{u}..HEAD`. An omitted endpoint means `HEAD`.

Path filters, individual revisions, `A...B` and `rev-list` options use
the original traversal. An all-zero base, as in a new-branch push,
also uses this traversal starting at the head, including its ancestors.

| Behavior | Complete range | Original traversal |
| --- | --- | --- |
| File checks | Each commit and the diff from the unique merge base to the head | Each selected commit |
| More than `MAX_COMMITS` (default 100) | Exit 2 even with `--force` | Prompt to check all, or truncate with `--force` or non-interactive input or output |
| Shallow clone | Exit 2 | Exit 2 if a required parent is missing |
| Changes outside allowed paths | Fail and continue on all events | Fail locally and in CI, except for a push with no PO or TEAMS changes in that commit |

In the original traversal, CI stops at a single-parent commit with
outside changes and no PO or TEAMS changes. On push this produces a
warning. Truncated selections count omitted commits as skipped.

For complete coverage, raise `MAX_COMMITS` or run `git fetch --unshallow`
as needed. A missing or ambiguous merge base also causes exit 2.
`final paths: unknown` means the final diff was skipped or failed.

### Translation regressions in local ranges and pull requests

For a complete two-dot range locally or in a pull request, the default
Git policy compares each changed PO at the merge base and head against
the same POT. A translation cleared in an intermediate commit and restored at
the head counts only in the edit history. New languages report current
coverage. Standalone `check-po` has no historical comparison.

Run `git po-helper check-commits main..HEAD` locally. The comparison uses
the same POT as the completeness check, built locally by default. To
use a specific template, add `--pot-file=po/git.pot`. Pull requests
continue to use the trusted template policy.

The changes summary compares complete translations in the two PO files.
It reports additions, removals and modifications. Use `-v` to include
unchanged translations. A separate summary groups regressions by kind
when any are found.

Losing a translation or an individual plural form fails the check.
A changed or uncertain plural mapping requires review (exit 1).
New fuzzy entries and translations changed back to the source text
can produce warnings. For example, three completed translations can
offset one loss and two new fuzzy entries. The complete count stays at
90 out of 100, but the loss still fails the check.

See [translation changes](docs/check-diagnostics.md#translation-changes)
for the counts and examples. `--pot-file=no` disables this comparison.

### File policy for complete ranges

The helper checks case-sensitive paths and modes before reading blobs
by object ID. It rejects type changes, mode changes and case collisions.
Added or modified files must be regular, non-executable files (`100644`).

| Path | Add or modify | Delete |
| --- | --- | --- |
| Direct `po/*.po` | Check syntax, locale, translation and filter | Warn |
| Direct `po/*.pot` | Warn and check Git project and config names by default | Warn |
| Nested PO such as `po/sub/fr.po` | Warn and run `msgfmt` and general PO format checks | Warn |
| `po/TEAMS` | Check team configuration | Reject |
| `po/.gitattributes` | Warn and check affected filters | Reject |
| Other files under `po/` and the exact path `.github/workflows/l10n.yml` | Warn | Warn |
| All other paths | Reject | Reject |

A `tree.review-required` warning alone does not fail the check.
Replacing a catalog with a directory fails even if a later commit
restores the file. POT comparisons cover surviving direct catalogs
touched in the range. A missing required object or failed attribute
query causes exit 2.

### Choosing a check-commits report format

`check-commits` writes the full report to stdout in plain text by
default (`--format=text`). Numbered range reports use space-aligned
tables and end with a Summary. To save a full Markdown report, run

```sh
git po-helper check-commits --format=markdown main..HEAD >report.md
```

Use `--markdown-preview=<file>` to generate a separate Markdown preview
for a PR comment in the same run. Either main report format works.
For example, to keep the full text report and a shorter preview, run

```sh
git po-helper check-commits --markdown-preview=preview.md \
    --markdown-preview-limit=30000 main..HEAD >full.log 2>errors.log
```

The preview defaults to 60,000 Unicode code points. The limit accepts
128 through 60,000 inclusive and requires a preview file. It counts
the truncation notice, headings, result and final newline. The default
leaves 5,536 characters for the workflow's comment wrapper, including
the commit, run link, folding tags and artifact name.

The preview keeps whole sections in order and reserves space for the
Summary. If the Summary is too long, its heading and result remain.
Unnumbered diagnostics stay together. Truncation leaves the main
report and exit code unchanged. Keep the preview file separate
from both stdout and stderr, including links and aliases such as
`/dev/stdout` and `/dev/fd/2`. A write failure on either report exits
with status 2. If stdout fails, the error goes to stderr and a writable
preview ends with `INCOMPLETE` unless quiet mode suppresses the result.

Warnings and violations belong to the report, even when labeled
`ERROR`. Argument errors, missing prerequisites and execution errors
go to stderr. A failure before the revision range is resolved leaves
stdout empty. Once checking starts, an execution error leaves the
report on stdout with an `INCOMPLETE` result. The Markdown preview
also includes the diagnostic when space allows.

### Reading the result in CI

Use the exit code first. Compare the last line of the report or
preview exactly before wrapping it in a comment. Both formats use
the same line, including for empty ranges, path filters, disabled
POT comparisons and early check errors.

| Exit code | Final line |
| --- | --- |
| 0 | `✅ Result: PASSED` |
| 0 | `✅ Result: PASSED WITH WARNINGS` |
| 1 | `❌ Result: FAILED` |
| 2 | `❌ Result: INCOMPLETE` |

A subject or translation can contain `WARNING` or even a sample result.
Searching the entire report can therefore give a false positive.
Quiet modes (`-q` and `-qq`) suppress the result line and leave an empty
preview. Usage errors can occur before a report starts. Treat a missing
or unfamiliar result as unknown and retain the exit code.

The helper protects external text in Markdown and escapes runner
command markers in diagnostics. Keep the workflow's `stop-commands`
guard when printing untrusted reports to GitHub Actions logs.
For older releases, check for the exact option in
`check-commits --help` before passing it.

### Other checks and options

Email errors do not stop the remaining checks. Each failed commit counts
once. Email and repeated-commit warnings alone exit 0. Both the default
and `-q` show these warnings and their advice. With `-qq`, only errors
and their advice remain visible for these checks. Filtering the output
does not affect counts or exit status.

If the signer's public key is unavailable, `check-commits` warns that
the signature could not be verified and continues without changing the
exit status. An invalid signature still fails the check. Use `--no-gpg`
to skip signature verification entirely.

### Choosing a project and template

`check-po` and `check-commits` default to Git (`--policy=auto`) locally,
on push and on pull requests. A missing or incorrect `Project-Id-Version`
fails the check and Git rules still apply. **For Gitk and other projects,
pass `--policy=generic` explicitly** to detect the project per PO.
This preserves the previous project settings, commit range and CI
reporting. `update` retains its existing project selection and options.

Run these offline examples from a checkout with the corresponding
catalogs staged and filters configured. The last command checks the
template itself, including Git configuration names in the messages.

```sh
git po-helper check-po --pot-file=no po/fr.po
git po-helper check-po --policy=generic --pot-file=no gitk/po/fr.po
git po-helper check-commits --pot-file=no -- -1 HEAD
git po-helper check-commits --policy=generic --pot-file=no -- -1 HEAD
git po-helper check-po --policy=git-l10n --pot-file=po/git.pot po/fr.po
git po-helper check-po po/git.pot
```

With `--pot-file=<path>`, default `check-po` runs the same Git catalog
checks as `--policy=git-l10n`, including validation of the template and
format flags. Without a fixed path, default `check-po` keeps local
template settings, including builds and `--pot-file=no`. Local and push
`check-commits` also keep local settings. Default `check-commits` on `pull_request`
and `pull_request_target` downloads the coordinator's template unless
you supply a POT path or disable comparison with `--pot-file=no`.
It rejects local builds and bare `use_if_exist` in this mode. Strict
`check-po --policy=git-l10n` accepts PO inputs only and requires a
comparison path. See [header checks and exceptions](docs/check-diagnostics.md#git-po-headers)
for the file scope, encoding rules and examples.

Both commands check
[Unicode and terminal controls](docs/check-diagnostics.md#unicode-and-terminal-controls)
by default, even if the header names another project. These checks remain
active with `--no-go-format-check` or `--pot-file=no`. Use `--policy=generic`
to opt out of Git-specific rules. Unicode diagnostics show an escaped
translation excerpt, the affected field and a suggested fix. Use `-v`
for rule identifiers, byte offsets, comparison evidence and the SHA-256
of the POT snapshot.

For default PR checks and Git `check-po` with a fixed POT path, only
`projects.Git.min_gettext_version` can override Git policy. Use `-v` to
see the source and version for all files, including history and nested
POs. The repository root's `.git-po-helper.yaml` must be a regular file
of at most 1 MiB. It takes precedence over `~/.git-po-helper.yaml` and
the built-in 0.14 minimum. A checkout can relax this requirement.

Use `--config=/trusted/policy.yaml` outside the checkout to replace both
files and pin the minimum, for example with this YAML.

```yaml
projects: {Git: {min_gettext_version: "0.14"}}
```

These two modes ignore configured download URLs, build commands and POT
settings.
`--no-go-format-check` restores the built-in Git minimum and skips
reading project overrides. Template selection stays the same.

With local template settings, both checks and `update` accept `--pot-file` with
`auto`, `download`, `build` (aliases `make` and `update`), `no` (alias
`false`) or `use_if_exist`. An empty value selects `auto`. Actions are
case-insensitive. A value containing `/` or ending in `.pot` (any case)
selects an explicit path and preserves its spelling. Other values
cause exit status 2 before the command processes any files or commits.

## Exit status

See [Reading check-commits and check-po reports](docs/check-diagnostics.md)
for example diagnostics, quiet modes and GitHub Actions defaults.

| Code | Meaning |
| --- | --- |
| `0` | The command succeeded. Warnings and ignored findings do not fail a check. |
| `1` | `check-po`, `check-commits` or `team --check` found a violation, a `compare` assertion failed, or a `version` constraint was unmet. |
| `2` | Invalid arguments, inaccessible input, missing dependencies or other execution errors prevented completion. This takes precedence over `1` across all checked files and commits. |

For PO files, `check-po` and `check-commits` use GNU `msgfmt --check`.
A confirmed catalog rejection returns `1`. A tool failure or an
unrecognized failure diagnostic returns `2`. The checker runs `msgfmt`
in the C locale to recognize its error summaries.

Trusted Git comparisons also compile the POT with `msgfmt` without `--check`
because templates can contain placeholder header values. If the Go
reader cannot extract entries accepted by gettext, the checker retries
with `msgcat` in memory. In that case line numbers can refer to the
normalized catalog. The POT digest always covers the original bytes.
An invalid template or failed extraction returns `2`.

For `check-po`, a mismatched Git filter follows `--report-file-locations`.
A missing stage-0 entry returns `2` even with `warn` or `none`. Use
`--no-check-filter` to skip that check. An ordinary `compare` succeeds
even when entries differ. A failed `update` returns `2`, including when
final validation fails after the merged file has replaced the original.

**Breaking change.** Earlier releases could return `1` for missing
dependencies and `255` for many failures. Upgrade the binary before
using this policy. There is no legacy mode.

A publishing job that allows translation findings can capture the
status of `check-po` directly, even with shell error handling enabled.
The following example stops on execution errors and unknown statuses.

```sh
set -e
rc=0
git-po-helper check-po po/zh_CN.po || rc=$?
case "$rc" in
    0) ;;
    1) echo "Warning: publishing with translation findings" >&2 ;;
    *) exit "$rc" ;;
esac
# Publish here.
```

## Commands

### Quality checking

| Command | Description |
|---------|-------------|
| `check-commits` | Check commits for l10n conventions. Usage: `check-commits [--] [<revision> ...] [-- <path> ...]`. Options: `--format`, `--markdown-preview`, `--markdown-preview-limit`, `--policy`, `--no-go-format-check`, `--force`, `--no-gpg`, `--no-use-mailmap`, `--commit-window`, `--pot-file`, `--report-file-locations`, `--report-typos`, `--check-initial-letter-case`. |
| `check-po` | Check Git translations and standalone POT files. Usage: `check-po <XX.po\|git.pot\|directory>...`. For Git project .pot files, also runs CamelCase config variable check (requires Documentation/config with .txt or .adoc files). Options: `--policy`, `--no-go-format-check`, `--core`, `--pot-file`, `--report-file-locations`, `--report-typos`, `--check-initial-letter-case`. |

Initial ASCII letter case checking is disabled by default because translations
may legitimately change word order or capitalization. Enable it explicitly with
`--check-initial-letter-case`. Its diagnostics follow `--report-typos` (`none`,
`warn`, or `error`); other typo checks are unaffected.

See [Checking literals in Git translations](docs/check-po-typos.md) for
the `--report-typos` rules and known coverage gaps.

### PO file operations

| Command | Description |
|---------|-------------|
| `compare` | Show changes between two PO files or versions. Default: output new or changed entries to stdout. With `--stat`: show diff statistics. Use `-r`, `--commit`, or `--since` for revision range. Usage: `compare [-r range] [[<src>] <target>]`. |
| `msg-cat` | Concatenate and merge PO/POT/JSON files. Usage: `msg-cat -o <output> [--json] [inputfile]...`. Output to file or stdout (`-o -`). Duplicate msgid: first occurrence by file order wins. |
| `msg-select` | Extract entries from PO/POT file by index range. Usage: `msg-select --range "3,5,9-13" <po-file>`. Range format: `3,5` (entries 3 and 5), `9-13` (entries 9–13), `-5` (first 5), `50-` (from 50 to end). |
| `stat` | Report statistics for a PO file. Usage: `stat <po-file>`. Outputs: translated, untranslated, same (msgstr equals msgid), fuzzy, obsolete. With `-c`/`--count`: print only content entry count (excluding header); missing files print `0` on stdout and an error on stderr. For review JSON report use `agent-run report`. |
| `update` | Update XX.po file. Usage: `update <XX.po>...`. Options: `--no-go-format-check`, `--no-location`, `--no-line-number`, `--pot-file`. |

### Team and version

| Command | Description |
|---------|-------------|
| `team` | Show team leader/members. Usage: `team [options] [team]...`. Options: `-a` (all users), `-c` (check members), `-L` (language), `-l` (leaders only), `-m` (members only). |
| `version` | Display the version of git-po-helper. Options: `--lt`/`--le`/`--gt`/`--ge`/`--eq` `<version>` to assert a version condition (partial constraints like `1` or `0.8` allowed). Comparison uses major.minor.patch only (ignores git-describe distance/`g<oid>`/dirty); the built version must have ≥3 numeric components (tags like `v1.0.0`, not `v1.0`). On failure prints ERROR on stdout and exits -1. |

When displaying leaders or members, `team` uses Git's mailmap to show
canonical names and email addresses. Git reads the worktree's `.mailmap`
and any sources configured with `mailmap.blob` and `mailmap.file`.
In a bare repository, Git defaults to `HEAD:.mailmap` when
`mailmap.blob` is unset. In an exported tree without Git metadata,
`team` uses a temporary repository to read the local `.mailmap`.
If none is available, `team` warns once on stderr and prints the original
contacts. Unmatched contacts are shown unchanged without a warning.
Use `git po-helper team --all --no-use-mailmap` to show the identities
from `po/TEAMS` directly. Language listings and `team --check` skip mapping.

### Agent commands (AI-assisted translation)

| Command | Description |
|---------|-------------|
| `agent-run` | Run agent commands for automation. Subcommands: `update-pot`, `update-po`, `translate`, `review`, `report`, `parse-log`, `show-config`. Uses git-po-helper.yaml for configuration. Options: `--prompt` (override prompt). For `translate` and `review`: `--use-local-orchestration`, `--batch-size`. |
| `agent-test` | Test agent commands with multiple runs and calculate average scores. Subcommands: `update-pot`, `update-po`, `translate`, `review`, `show-config`. Options: `--runs` (number of runs, default 3), `--dangerously-remove-po-directory`. For `translate` and `review`: `--use-local-orchestration`, `--batch-size`. |

See [docs/agent-commands.md](docs/agent-commands.md) for agent configuration and detailed usage.
