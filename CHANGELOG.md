# Changelog

Changes of git-po-helper.

## 0.13.0 (2026-12-24)

### Build requirements

* Building from source now requires Go 1.26.0 or later, up from Go 1.16.
  CI tests Go 1.26.x and the latest stable Go release on Linux.

### Breaking changes

* `check-po` and `check-commits` now apply Git localization rules by
  default, even if the PO header names another project or omits
  `Project-Id-Version`. For Gitk and other projects, pass
  `--policy=generic` to select rules from each catalog.
* Both commands now write reports to stdout and send usage and
  execution errors to stderr. Update scripts that read diagnostics
  from stderr. Use the exit status to distinguish success (0),
  failed checks (1) and incomplete checks (2).
* Generic PO checks now default to gettext 0.14 even if a project only
  configures a POT file. Projects using `msgctxt` can declare a minimum
  of `"0.15"` or newer. See the [migration example](README.md#migrating-projects-that-use-message-contexts)
  for configuration and the temporary opt-out.
* HTTPS template downloads now verify the server certificate and
  hostname for all projects. If your template server uses a private
  certificate authority, install its CA certificate in the trust store
  on each machine or CI runner that downloads the template.
* `check-commits` now checks every commit and the final merge-base diff
  for a single two-dot range without path filters, including the default
  upstream range. Shallow clones and ranges exceeding `MAX_COMMITS` exit
  2 even with `--force`. An all-zero base uses the original traversal
  starting at the head.
* Complete ranges reject changes outside `po/` even on push, except for
  `.github/workflows/l10n.yml`. They reject invalid modes, case collisions
  and deletion of `po/TEAMS` or `po/.gitattributes`. Nested PO files now
  trigger a review warning and undergo `msgfmt` and general format checks.

### Translation checks and reports

* Check Git PO headers, UTF-8, Unicode controls, plural forms and
  C, Perl and shell formats. Use `--pot-file=po/git.pot` to check
  against a local template, including its format flags. Pull request
  checks use the coordinator's template by default.
* `check-commits` compares translations at the merge base and head
  for complete local and pull request ranges. Losing a translation
  or a plural form fails the check. New fuzzy translations can trigger
  warnings even when the total number of translations increases.
* `check-po` reports translation counts per file, template differences
  and optional `--core` coverage. Examples point to the original PO
  or POT line. Use `-v` to see all affected entries.
* Both commands support [Markdown reports](docs/check-diagnostics.md)
  with `--format=markdown`. For a shorter pull request comment, use
  `check-commits --markdown-preview=preview.md` alongside the full report.

### Localization checks

* `check-commits` validates sign-off trailers and checks signer
  identities against authors and committers on pull requests. It also
  checks team registrations and contact changes in `po/TEAMS`.
* `check-commits` now skips subject length checks for merge commits,
  matching the existing exemption for body lines.
* Edited direct catalogs in complete ranges require a supported filter
  in the committed attributes. Use `--no-check-filter` to skip both
  filter and location checks.
* `check-po` and `check-commits` reject malformed catalog names such
  as `po/fr_.po` and `po/fr.po.po`.
* Filter commits by path with `git po-helper check-commits main..HEAD -- po/fr.po`.
  Git resolves paths relative to the current directory. The command
  checks each selected commit in full, including changes to other files.
  A leading `--` still passes options to `git rev-list`. Use a second
  `--` before paths, as in `git po-helper check-commits -- --all -- po/fr.po`.
* `check-commits` now warns when the same author changes the same
  `po/*.po` file twice in a rolling 30-day window. Three or more
  commits in one window fail the check. Only selected non-merge
  commits count, using author dates. Set `--commit-window=60d` or
  `--commit-window=2m` to use a 60-day window.

### Git mailmap

* `check-commits` uses Git's mailmap to group commits by author and
  compare authors with committers. Other checks still use the original
  names and email addresses.
* `team` displays canonical names and email addresses for leaders and
  members. If no mailmap is available or the lookup fails, it warns
  once and shows the original contacts.
* Use `--no-use-mailmap` with either command to keep original identities.

## 0.12.2 (2026-12-18)

### Pull request maintenance

* [PR triggers](scripts/README.md#preview-check-or-trigger-localization-runs)
  now use the `l10n-retest` label. Create it once in the target repository.
  The script removes any stale copy from the PR, adds the label and
  immediately posts `/retest` unless you specify `--no-comment`.
* Trigger checks on any PR target branch. Both the label and
  `--use-close-reopen` modes use the PR event's base commit without
  querying the current branch tip.
* Check recent `pull_request_target` runs for duplicate builds. Ignore
  skipped checks from unrelated label events and stop if GitHub denies
  access to job history.

## 0.12.1 (2026-12-18)

### Localization checks

* Group warnings and errors with their causes and suggested fixes in
  `check-commits` and `check-po`. Preserve exit codes and reporting levels.
* Reject missing, malformed or no-reply email addresses for authors,
  committers and sign-offs. Warn about these addresses in other
  `*-by` trailers and about repeated updates to the same translation.
* Accept the `ci: ` subject prefix when the only changed file is
  `.github/workflows/l10n.yml`.
* Add [signature verification tools](contrib/gpg/README.md) to inventory
  signed commits and generate an SSH allowed signers file.

### Pull request maintenance

* [PR triggers](scripts/README.md#preview-check-or-trigger-localization-runs)
  now post `/retest` immediately before dispatching `l10n.yml` on master.
  Use `--no-comment` to suppress the comment or `--use-close-reopen` to
  request the previous trigger method.
* Check both automatic and manual runs before triggering. Verify the
  commits in a completed manual run's report before skipping a retest.

## 0.12.0 (2026-12-17)

### Breaking changes

* All commands now exit with `0` on success (including warnings), `1`
  for confirmed check violations, failed comparison assertions or
  unmet version constraints, and `2` for usage, input or execution
  errors. Execution errors take precedence over findings. Update
  scripts that expect `255`. See the [CI example](README.md#exit-status).
* `check-po` returns `2` if it cannot read the staged PO, even with
  `--report-file-locations=warn` or `none`. Stage the file first or use
  `--no-check-filter` to check a standalone PO.
* `check-commits` now warns and continues when the signer's public key
  is unavailable. An invalid GPG signature still fails the check.
* Unknown `--pot-file` values now fail before processing starts. Use
  `--pot-file=no` to disable template comparison explicitly.

### Translation checks

* Resolve templates separately for each project and reuse validated
  templates within a batch. Report why completeness and entry order
  checks were skipped when a template could not be loaded.
* Preserve literal backslashes and numeric escapes across PO string
  boundaries. Recognize format argument conflicts and leading or
  trailing newline mismatches in singular and plural translations.
* `check-commits` reports how many commits were skipped when the range
  exceeds `MAX_COMMITS` and explains when Git must fetch objects on demand.

### Pull request maintenance

* Use the new [Python scripts](scripts/README.md) to list open pull
  requests, preview batch comments and refresh localization checks.
  Use `--send` to post comments or `--trigger` to refresh checks.
  The scripts check for duplicate comments and matching workflow runs
  before making changes.

## 0.11.2 (2026-12-14)

### Release binaries

* Add a statically linked Linux arm64 binary and its SHA-256 checksum
  alongside the Linux amd64 and macOS arm64 downloads.
* Run the full release test suite once on Linux amd64 and cross-compile
  both arm64 binaries on the same Ubuntu runner. Regular CI continues
  to test on macOS.

## 0.11.1 (2026-12-14)

### Release binaries

* The Linux amd64 binary is statically linked and no longer requires
  glibc. The macOS arm64 binary now targets macOS 13 Ventura, down
  from macOS 26 in 0.11.0. Both downloads include SHA-256 checksums.
* `check-commits` now validates commit encodings with Go's `x/text`
  decoders. Supported encoding names can differ from those recognized
  by the system's `iconv` library.

### Building from source

* Use `make build RELEASE=1` for a smaller binary with debug information
  and local build paths removed. The default build keeps debug
  information. Switching modes no longer requires `make clean`.

## 0.11.0 (2026-12-14)

### Translation review

* `compare` includes comparison sources and an input digest in JSON
  output, including on stdout. Use `--without-context` for plain gettext
  JSON or PO output. Automated reviews now use a self-contained
  `review-input.json`. Existing PO and plain JSON inputs remain readable.
* Save review prechecks in `review-result.json`, including obsolete-entry
  risks when there are no entries to send to an agent. Reports can show
  saved checks offline after verifying the review input digest.
* `agent-run review --report` can fill in missing prechecks for imported
  results and retry checks skipped because `po/git.pot` was missing.
  Local orchestration uses the same reporting path when reusing results.

### Translation checks

* Check location comments in the entire staged PO, including the first
  entry of a headerless catalog. Apply the same default location policy
  to every commit checked by `check-commits`.

## 0.10.0 (2026-12-04)

### Translation checks

* `check-po` and `check-commits` now report which part of a translated
  Git example changed, including subcommands, options and fixed values
  such as `diff` in `git am --show-current-patch=diff` and `origin` in
  `checkout.defaultRemote=origin`.
* Detect missing flags, operands and separators in command usage, along
  with changes to revision expressions, refspecs, paths, shell variables,
  rebase instructions and function calls. See the
  [literal checking rules](docs/check-po-typos.md) for examples.
* Reduce false alarms for localized placeholders, reordered command
  examples and punctuation around options. In particular, Bulgarian
  translations can localize the limit in `--filter=blob:limit=<n>`,
  and Traditional Chinese option lists can use the separator `、`.
* Validate PO location comments against the Git index in `check-po`
  and the selected commit in `check-commits`. A missing filter warns
  and uses the default no-location policy. Both commands apply the
  same policy locally and in GitHub Actions.

### Translation teams

* Require a valid leader for newly added teams in `po/TEAMS` and flag
  a leader's email address repeated in the members list. Existing teams
  without a leader can still be maintained.

### Build and testing

* Run `make build` (or `make all`) to build the program. Running `make`
  now lists the available targets.
* Add offline regression checks against Git v2.56.0 translation catalogs.
  Rule tests verify the reported diagnostic in both local error mode and
  GitHub Actions warning mode.

## 0.9.3 (2026-12-03)

### Translation review

* Save review provenance for automated and manual reviews, including the
  comparison endpoints and input digests. Verify the saved context when
  reopening a report or resuming an interrupted review.
* Keep snapshots of successful `agent-test` review runs and aggregate runs
  with matching review inputs.
* Check translation entries against the POT, persist the check results,
  and support reopening reports that contain only obsolete entries.
* Display review issue severity as P0, P1, or P2.

### PO validation

* Add `--check-initial-letter-case` to `check-po` and `check-commits` to
  opt in to checking the initial ASCII letter case of translations.
* Have `update` validate the resulting PO file with `msgfmt`.

### Project maintenance

* Add a security policy and vulnerability reporting instructions
  (by @B2-muhammed).
* Harden GitHub Actions workflows and document their maintenance.

## 0.9.2 (2026-09-28)

### check-po

* feat(check-po): detect PO entry order mismatch vs POT; report when
  shared entries differ in relative order (ignore POT-only / PO-only),
  and hint `make po-update PO_FILE=po/XX.po` in the Git project

### compare

* fix(compare): treat a missing old PO as empty for newly added files
  under `--commit`/`--since`/`-r`, so all entries are reported as added
  (including `--stat`) without relying on localized `git show` stderr

### agent-run review

* fix(agent-run-review): compute `total_entries` when review batches lack
  it by summing per-batch totals and falling back to `GetPoStats` on the
  input PO

### tests / Go 1.16

* fix(util): make test env helper compatible with Go 1.16 via
  build-tagged `setTestEnv` (avoid `testing.T.Setenv` on older toolchains)

## 0.9.1 (2026-09-18)

### check-po typos

* fix(check-po): ignore short config-like keep-words under 6 letters
  (e.g. Spanish/Portuguese `p.e.`) so real variables like `color.ui`
  remain checked without per-locale smudge entries for abbreviations

### agent-run review / report

* feat(review): prefer JSON for review-input/output in `--report`;
  resolve `.json` first with `.po` fallback, and write applied
  suggestions in the matching format so gettext builds are not broken
  by temp `.po` files under `po/`

## 0.9.0 (2026-09-17)

### version command and build

* feat(version): add `--lt`/`--le`/`--gt`/`--ge`/`--eq` to assert the
  running version; print version on stdout, print ERROR on stdout and
  exit -1 on mismatch; compare major.minor.patch only (ignore
  git-describe distance / `g<oid>` / dirty); reject short tags like
  `v1.0`
* build: `VERSION-GEN` falls back to the first `## X.Y.Z` in
  `CHANGELOG.md` when `version` file and `git describe` are unavailable
  (GitHub source zip / no tags)
* test: require CHANGELOG top version >= built version so changelog is
  updated before tagging
* test: cover `VERSION-GEN` sources (`version` file, CHANGELOG, default)

### stat and PO/JSON tooling

* feat(stat): add `-c`/`--count` for content entry count (excluding
  header); missing files print `0` on stdout and error on stderr
* test: lock content-based PO/JSON detection for non-`.po`/`.json`
  paths (e.g. `.tmp`)
* docs: align empty-selection docs with empty-file behavior for
  `msg-select` / `msg-cat` / `compare`

### check-po / check-commits and GitHub Actions

* feat(util): align PO checks with git attributes; warn when on-disk PO
  differs from filter clean output; improve bare-repo / partial-clone
  path handling via `FileRevision` and `GetRepoRelPath`
* fix(flag): resolve `GitHubActionEvent` from CI env; honor explicit
  `--report-typos` under GitHub Actions
* Makefile: add `gh-it` / `gh-ut` to simulate GitHub Actions locally
* test: fix GitHub Actions env drift in unit and integration tests

### agent-run and misc

* feat(agent-run): markdown-style review report for `--report`
* util: log review file fetch from commit only when revision is set

## 0.8.4 (2026-04-17)

### check-commits and check-po

* feat(check-po): improve PO filter mismatch errors and trim diff (README-oriented guidance, embedded clean command, 10-line cap)
* feat(util): use `git check-attr --source` with the inspected commit for PO filter checks (bare promisor partial clones); extend `CheckPoFileWithPrompt` with `attrSourceCommit`

## 0.8.3 (2026-04-17)

### check-commits and check-po

* feat(check-commits): run PO filter check on checkout blobs (repo-relative path); add `--no-check-filter` for check-po and check-commits
* feat(check-commits): record newest-in-range commit per changed path for tip vs history behavior
* feat(util): for non-tip revisions in history, PO filter mismatches warn only and do not fail the overall check
* fix(util): measure subject/body 72-column limit with display width (`go-runewidth`), not UTF-8 byte length
* fix(check-commits): include `git rev-list` stderr in errors for easier debugging of bad ranges/pathspecs

### Agent run / agent-test

* feat(agent-run): review report lists low-score issues with description, msgid, and suggested msgstr
* feat(agent-run): `-p` / `--prompt` with no subcommand runs the agent once (direct mode); hoist `--agent` to parent command
* feat(agent-test): hoist `--agent` / `--runs` to persistent flags; add `-p` shorthand and direct multi-round mode without a subcommand

### Configuration

* fix(config): default embedded `agent-test.runs` to 3 so it matches CLI help and `ResolveAgentTestRuns`

### Dictionaries

* dict(bg): update smudge table for git 2.50.0
* dict(sv): update smudge table for git 2.54

## 0.8.2 (2026-03-31)

### Agent review/translate workflow

* feat(agent-run): add `agent-run review --report <dir>` and deprecate/hide legacy `agent-run report`
* feat(agent-run): parameterize review paths and report by PO file or directory
* feat(agent): pass `agents_md` path placeholder for translate/review prompts
* feat(agent-run): fall back to local orchestration when `AGENTS.md` is missing beside target PO
* feat(agent-run): resolve PO paths relative to git repository root for translate/review
* feat(agent-run): require explicit `XX.po` argument for translate and review
* refactor(agent-run): remove unused `--use-agent-md` option
* fix(agent): tolerate non-repository environments in config flow and correct update-po path checks
* feat(agent-run): require Git l10n tree preconditions for update-pot/update-po
* chore(agent-run): hide debug-only `parse-log` subcommand

### update/check-po and command behavior

* fix(update): tighten `CmdUpdate` validation, path handling, and post-check state
* refactor(update): require explicit PO path and drop automatic `po/` prefixing
* refactor(update): rename update-related options for clearer semantics
* test(util): add `CmdUpdate` unit tests and shared utiltest helpers
* fix(check-po): run typo checks only for Git project POT/PO flows
* test(util): add `CmdCheckPo` paths test with `GIT_CEILING_DIRECTORIES`

### gettext / locale / data

* fix(gettext): handle `#~|` continuation lines for multi-line previous msgid
* fix(gettext): fix `#|`/`#~|` previous-line roundtrip behavior in JSON conversion
* test(gettext): add PO->JSON->PO roundtrip test with `msgcat` comparison
* test: add more gettext/PO roundtrip coverage
* feat(data): add ISO 15924 script-code dataset support
* feat(helper): extend locale zone validation with ISO 3166 and ISO 15924
* refactor(helper): split `GetPrettyLocaleName` into `ValidateLocale` and `FormatLocaleName`

### Misc

* fix(report): tighten spacing for report sections without a prompt
* typo: fix function name `CheckWithPotFile`
* refactor(check-commits): scan all changed files for each commit
* check-pot: add option parameter to skip POT comparison in specific flows
* chore: remove rarely used `init` and `check` subcommands

## 0.8.1 (2026-03-19)

### check-po and POT / CamelCase

* refactor: remove check-pot subcommand; move CamelCase config check into check-po when input is .pot and Project is Git
* refactor(check-pot): use parsed PO (po.Entries MsgID/MsgIDPlural) for CamelCase check instead of msgcat; drop os/exec dependency
* refactor(check-pot): report CamelCase errors via ReportSection with entry line (L<n>), config variable name, and msgid excerpt; success line shows entries/variables counted
* feat(check-po): accept .pot in addition to .po; for Git project .pot run CamelCase check (Documentation/config required)
* fix(check-pot): error message reports total entries, config variables, and mismatched count

### Configuration

* feat(config): add top-level `config` command; remove show-config from agent-run/agent-test
* feat(config): load POT project overrides from .git-po-helper.yaml (projects key; merge with built-in, ~/.git-po-helper.yaml, repo root)
* refactor(config): rename agent.go to config.go for unified config (agent + POT project settings)
* config: add settings for gitk project

### gettext / PO format

* gettext: introduce GettextPO; ParsePoEntries returns (`*GettextPO`, error) with HeaderEntry and Entries
* gettext: add GetMeta and GetProject to GettextPO; ignore meaningless blank lines in PO parsing
* feat(gettext): add msgctxt support (Phase 2); Phase 3 #= flag lines; Phase 4 MsgCtxtPrevious round-trip, 7.2 Option A
* refactor(gettext): store previous msgctxt/msgid in comments only; remove RawLines, build PO from fields only
* refactor(util): phase 1 PO parser refactor (classifyPoLine, poParseState) for gettext-format plan
* docs: add gettext PO and gettext JSON format design documents

### check-po (syntax, compatibility, locale, filter)

* feat(check-po): gate gettext compatibility by MinGettextVersion (0.15+ msgctxt/#|/#~ msgctxt; 0.16+ #~|)
* feat(check-po): add header meta newline validation; reject location comments with line numbers (--report-file-locations)
* feat(check-po): add gettext version compatibility checks
* fix(check-po): report correct entry line (EntryLocation) in compatibility and location errors
* fix(check-po): require non-empty args; treat each arg as file or dir (no recursion), require .po extension
* refactor(check-po): rename checkPoSyntax to checkPoWithMsgfmt; move obsolete check to po object; check-attr filter and format
* refactor(check-po): check incomplete translations per file; use parsed po in checkTyposInPoFile
* refactor(check-po): use ParsePoEntries and compare/stat-po in check-po-pot; user-friendly report format with section headers
* refactor: remove multi-version gettext, use single msgfmt
* refactor: rename po/XX.po to "PO file" in messages

### POT file and project config

* pot-file: refactor --pot-file via ProjectPotConfig (Init, effectiveAction, buildDir, potFilename)
* UpdatePotFile and check-commits use GetProjectPotConfig and AcquirePotFile; GitHubActionEvent checks GITHUB_ACTIONS

### Locale / helper

* refactor(helper): GetPrettyLocaleName returns (string, []error) to report all locale validation errors
* feat(helper): validate lang all lowercase and zone all uppercase for locale; collect multiple errors (invalid ISO 639/3166)
* fix(helper): update check-po, check-core-po, init, update to handle []error and report each

## 0.8.0 (2026-03-14)

### Agent commands (agent-run, agent-test)

* feat: add agent-run and agent-test with update-po, update-pot, translate, review subcommands
* feat: support multiple AI agents (Claude, Codex, OpenCode, Gemini, Qwen, Qoder)
* feat: stream-json real-time output with type-specific icons (🤔 thinking, 🤖 text, 🔧 tool, 💬 user)
* feat: parse Claude/Gemini assistant content (text, thinking, tool_use) and user tool_result
* feat: improve Codex JSONL parsing (thread.started, item.started/completed, turn.completed)
* feat: improve OpenCode message output with tool input/output display
* feat: add Kind field for type-safe agent detection (claude, codex, opencode, gemini, qoder)
* feat: truncate long command display (256 + 128 bytes) and indent/wrap multi-line output at 80 chars
* feat: agent-test review aggregates JSON and uses lowest score per msgid
* feat: add --range, --commit, --since and two-file support to review commands
* feat: add --use-local-orchestration and --use-agent-md (rename from --all-with-llm) for review/translate
* feat: translate/review local orchestration aligned with po/AGENTS.md Task 3 and Task 4
* feat: review reads result from disk (po/review-done.json written by agent), not stdout
* feat: add report subcommand (agent-run report) to replace stat --review; return JSON path and improve output
* feat: add --batch-size for review batching; default batch size 100 (align with AGENTS.md)
* feat: invoke agent to fix PO when msgfmt fails (fix-po flow)
* feat: add NumTurns and execution time to agent-test output; execution time in agent-run summary
* fix: flush stdout so agent output appears without -v
* fix: route error output to stderr in main; send interactive prompts to stderr in compare
* fix: resolve golangci-lint unused/errcheck/govet/ineffassign

### Compare command

* feat: rename diff to compare, add --stat requirement
* feat: add --commit and --since, refine -r range parsing (a..b, a.., a)
* feat: merge new-entries into compare (default mode outputs new/changed entries)
* feat: add --json for JSON output; add --no-header to omit header
* feat: add JSON format support for input files
* feat: add --msgid for msgid-only comparison (ignore msgstr/fuzzy changes)
* feat: add --assert-no-changes and --assert-changes for CI
* feat: add -o/--output to write to file
* fix: skip obsolete entries in PoCompare loop

### msg-select and msg-cat

* feat: add msg-select command to extract PO/POT entries by index range
* feat: add msg-cat subcommand to merge PO/POT/JSON files (first occurrence of each msgid wins)
* feat: msg-select supports gettext JSON input and --json output; PO↔gettext JSON round-trip
* feat: add --head, --tail, --since as range shortcuts; allow without --range to select all
* feat: add --unset-fuzzy and --clear-fuzzy to msg-select and msg-cat
* feat: add --no-header to omit header; add -o/--output to write to file
* feat: add entry state filter options; support obsolete entries (#~ and #~|) in PO parsing and JSON
* fix: write empty file when no entries selected (no header-only output)
* fix: accept empty JSON input for msg-select and msg-cat

### stat command

* feat: add stat command for PO file statistics
* feat: support gettext JSON input; support multiple PO files
* feat: derive json and po from --review path, no args required; add Total() and POT file tests
* fix: count same-as-source entries as translated; fix stat-po count logic

### PO / gettext

* feat: add strDeQuote, BuildPoContent and ParsePoEntries round-trip test
* feat: set PoEntry.IsFuzzy from #, fuzzy flag comments; keep fuzzy state only in GettextEntry.Fuzzy
* feat: gettext JSON structs and header split for PO→JSON; PO format strings in GettextEntry for escape handling
* fix: allow blank lines in header comment block
* fix: preserve quotes in PO file header continuation lines; store PO format strings for consistent escape handling
* fix: convert absolute PO file path to relative path for git show

### Review

* feat: apply review suggestions to output PO file (applyReviewJSON); add IssueCount(), exclude score-3 from "With issues"
* feat: add ReviewIssue score enum constants (Critical, Major, Minor, Perfect); add gjson fallback for malformed LLM JSON
* feat: align review local orchestration with AGENTS.md Task 4 (review-input.po, review-todo.json, review-done.json, review-batch.txt)

### Configuration and prompts

* feat: add --config flag and unified config merge with default
* feat: add --prompt option to override prompts
* feat: add multiple AI agent configurations
* feat: add local-orchestration-translation and local-orchestration-review prompts
* feat: add prefix @ introducing po/README.md in prompts; update review prompt with quality checklist and JSON format
* feat: use Go template placeholders {{.source}}, {{.prompt}}, {{.dest}} in prompts

### Tests and documentation

* test: add integration test for translate --use-local-orchestration; PO round-trip and msg-select zh_CN example
* test: remove jq dependency in t0123 for cross-platform; isolate unit tests from GIT_DIR/GIT_WORK_TREE in pre-commit
* docs: add agent-commands.md, design docs for update-pot, update-po, translate, review; update README and AGENTS.md
* docs: document commit conventions for agents; use {{.source}} and {{.prompt}} in config docs

## 0.7.6 (2026-02-07)

* update: new option --no-file-location and --no-location
* update: use --add-location=file to remove location by default
* pot-file: change default to 'auto' with smart detection
* team: show members only with -m, and use -a to show all
* test: fix team members test case and add --all option test
* test-lib: sync with git-test-lib project
* actions: upgrade github actions versions (checkout v3->v5, setup-go v4->v6)
* docs: add AGENTS.md project guide and AI assistant config files

## 0.7.5 (2024-04-25)

* dict: dirty hacks on bg for git v2.45.0
* test: prepare for upgarde test repositories
* team: add -L to show language
* dict: update smudge table for bg for new keepwords
* dict: change KeepWordsPattern and add test cases
* Stop pretending that the l10n.yml workflow is outside git-l10n's ownership


## 0.7.3 (2024-02-10)

* dict: ca: new smudge entries
* dict: loose pattern to find typos of "refs/"
* dict: add pattern to find typos of refspecs
* typo: use more general expressions "mismatched patterns"
* test: use git-test-lib as our test framework


## 0.7.0 (2023-11-28)

* dict/bg: Smudge both msgId and msgStr
* util/bg: do not check boundary characters
* refactor: change style of definition for SmudgeMaps
* Fix typos: unmatched -> mismatched
* test: fixed chain-lint error in test cases
* test: replace sharness with git test-lib test framework
* actions: upgrade version of actions/checkout and actions/setup-go
* actions: do not run golint for go 1.17


## 0.6.5 (2023-08-07)

* test: no illegal fields among core commit metadata
* util: username must have at least one non-space character
* Download pot from master branch instead of main


## 0.6.4 (2022-09-27)

* dict: sv: new smudge entry for git 2.38
* refactor: ioutil package is obsolete for go 1.18
* dict: bg: new smudge entry for git 2.38
* dict: use ordered list for SmudgeMaps
* Add opiton --report-file-location=<none,warn,error>
* refactor: new option --report-typos=<none,warn,error>
* Show output of partial clone in debug level
* test: add test cases for "git-po-helper check-pot"
* bugfix: more diff entries should be ignored in output
* CI: lower version for golang is 1.16 now
* chekc-pot: find mismatched config variable in put file
* check-pot: show config variable in manpage or po/git.pot
* refactor: check-po: refactor to reuse scanning of po file
* repository: not panic if not in git.git repository
* Change repository name which holding pot file to pot-changes
* check-commits: do not check removed files
* Do not allow too many obsolete entries in comments
* Warn if there are untranslated, fuzzy or obsolete strings
* Rename option "--check-pot-file" to "--pot-file"
* When update XX.po, get latest pot file by downloading
* Quit if fail to download pot file
* refactor: create pot file using UpdatePotFile()
* Instead of using tmpfile for PO_FILE, use po/XX.po
* refactor: show prompt even for empty message
* Format output for core pot checking
* Tweak message for removing file-locations
* Tweak message for missing translation
* Do not show download progress in github actions
* TEAMS: show filename of po/TEAMS in error messages
* Documentation: update README and s@po-core/@po/@
* Add horizontal lines before report errors
* Fix go 1.4 incompatible issue: use ioutil.ReadAll
* Update po/git.pot and check missing translations
* check-commits: new checks for github-action
* check-po: new option "--check-file-location" to check no locations
* update: call make po-update if available
* init: call make po-init if available
* Show horizontal lines to separate groups of messages
* test: run test on git 2.36.0
* refactor: check commit changes using "diff-tree -z"
* refactor: return array of string instead errors
* refactor: add new helper functions to show error messages
* Makefile: find source files using git-ls-files
* Makefile: build before test
* contrib: update drivers for po diff and clean
* github actions: only run golint for go 1.17
* refactor: fix issues found by staticcheck
* contrib: filter to commit po files without location lines
* contrib: use msgcat for diff driver
* dict: remove typos section for bg as it is handled
* diff: ignore msgcmp return error


## 0.4.6 (2021-12-16)

* go mod: upgrade goconfig to 1.1.1
* dict: change 1 entry for bg smudge table
* dict: add 2 entries for bg smudge table
* dict: add smudge table for Korean language
* Suppress errors of commit-date drift for github actions
* refactor: check using golangci-lint
* Fix golint warnings
* Do not check line width for signatures and merge commit
* Use all versions of gettext installed to check po files
* dict: more entries for smudge table of bg language
* refactor: move global replace dict to seperate smuge maps


## 0.4.5 (2021-11-6)

* Only turn on hints if set gettext.useMultipleVersions
* Check gettext 0.14 incompatible issues
* refactor: add standalone package "gettext" to collect gettext
  versions and show hints
* dict: update smudge map for sv.po


## 0.4.3 (2021-10-22)

* Smudge on msgStr to suppress false positive for checking typos..
* Check mismatched "%(fieldname)" in format of git-for-each-ref.
* Test on po files of git 2.31.1 and latest version.


## 0.4.2 (2021-9-9)

* t0043: add check-commits test cases for partial clone
* Use goconfig to check git config for partial clone
* Show number of missing blobs fetching from partial clone
* Fix go 1.17 panic issue by update pkg golang.org/x/sys.


## 0.4.0 (2021-9-4)

* check-commits: can be run with bare repository
* check-commits: fetch missing blobs in a batch from partial clone
* Support new github-action event: `pull_request_target`
* Scan typos for option name with numbers
* check-commit: add new option "--github-action-event"
* check-commits: raise an error if fail to run rev-list
* check-commits: handle new branch action: <ZERO-OID>..<new-branch>
* Stop scanning if find no git-l10n related commit
* check-commits: fall back to threshold if too many commits
* Force colored log output for github-action
* refactor: use `util.Flag*` to get viper cached settings
* Add "iso-\*.go" so we can use "go install"
* test: exit with failure if downloading test repo fails


## 0.3.0 (2021-8-17)

* Running check-commits will check typos for each commit.
* Try to reduce a certain false positives when checking typos.
* test: run test on .po file from download git package.
* New option "--report-typos-as-errors" when checking typos.


## 0.2.0 (2021-8-9)

* check-po: do not check fragment keep words in a unicode string
* check-po: find typos in two directions
* test: add .po examples and search typos in examples


## 0.0.6 (2021-8-7)

* Check more types: command names, options, and shell variables.
* Update warning message for unable to locate gettext 0.14.
* github-action: add test on macOS.


## 0.0.5 (2021-7-3)

* Run CI using github action instead of azure-pipeline
* check-po: check typos of mismatched variable names
* Show number of commits checked
* Commit time is UTC time, no need to check offset


## 0.0.3 (2021-6-3)

* version: do not run pre-checks for version cmd
* check-commits: refactor warnings for too long subject
* bugfix: fix false positive for reporting no s-o-b
* team: show commit ID when fail to parse TEAMS file
* check-commits: checkout po/TEAMS to tmpfile before checking
* diff: update diff command output
* check-commits: check commit older than a half year
* azure pipeline: new trigger branch - pu


## 0.0.2 (2021-5-14)

Improvements:

* Add azure pipeline for build and test git-po-helper.
* Add GPL v2 license.
* Add README.md
* Makefile: run "go generate" when necessary

Bugfix:

* test: fix sed compatible issue in test cases
* test: make stable iconv output for test
* bugfix: filepath.Walk panic for non-exist dir


## 0.0.1 (2021-5-14)

The first release of git-po-helper.
