# Agent Commands Documentation

The `agent-run` and `agent-test` commands allow you to integrate code agents (like Claude, Gemini, etc.) into the git-po-helper workflow for automating localization tasks.

## Overview

These commands use configured code agents to automate various localization operations:

- **agent-run**: Execute agent commands for automation
- **agent-test**: Test agent commands with multiple runs and calculate average scores

## Configuration

Both commands read configuration from `git-po-helper.yaml` files. A `--prompt` flag can override the prompt from configuration. The configuration can be placed in:

1. **User home directory**: `~/.git-po-helper.yaml` (lower priority)
2. **Repository root**: `<repo-root>/git-po-helper.yaml` (higher priority, overrides user config)

The repository config takes precedence over the user config when both exist.

### Configuration File Format

```yaml
default_lang_code: "zh_CN"   # or system locale (LC_ALL/LC_MESSAGES/LANG)
prompt:
  update_pot: "update po/git.pot according to po/README.md"
  update_po: "update {{.source}} according to po/README.md"
  translate: "translate {{.source}} according to po/README.md"
  review:
agent-test:
  runs: 1
  pot_entries_before_update: null
  pot_entries_after_update: null
  po_entries_before_update: null
  po_entries_after_update: null
  po_new_entries_after_update: null
  po_fuzzy_entries_after_update: null
agents:
  claude:
    cmd: ["claude", "--dangerously-skip-permissions", "-p", "{{.prompt}}"]
    kind: claude
    output: json
  codex:
    cmd: ["codex", "exec", "--yolo", "{{.prompt}}"]
    kind: codex
    output: json
  opencode:
    cmd: ["opencode", "run", "--thinking", "{{.prompt}}"]
    kind: opencode
    output: json
  gemini:
    cmd: ["gemini", "--yolo", "{{.prompt}}"]
    kind: gemini
    output: json
  echo:
    cmd: ["echo", "{{.prompt}}"]
    kind: echo
```

### Configuration Fields

#### Prompt Templates

- `prompt.update_pot`: Prompt for updating the POT file
- `prompt.update_po`: Prompt for updating a PO file (uses `{{.source}}` placeholder)
- `prompt.translate`: Prompt for translating a PO file (uses `{{.source}}` placeholder)
- `prompt.local_orchestration_translation`: Prompt for batch JSON translation when using `--use-local-orchestration` (uses `{{.source}}` and `{{.dest}}` placeholders; loaded from `config/prompts/local-orchestration-translation.md`)
- `prompt.review`: Prompt for reviewing translations in a PO file (uses `{{.source}}` placeholder)

#### Agent Test Configuration

- `agent-test.runs`: Default number of runs for `agent-test` (default: 3)
- `agent-test.pot_entries_before_update`: Expected POT entry count before update (null or 0 to disable)
- `agent-test.pot_entries_after_update`: Expected POT entry count after update (null or 0 to disable)
- `agent-test.po_entries_before_update`: Expected PO entry count before update (used by update-po)
- `agent-test.po_entries_after_update`: Expected PO entry count after update (used by update-po)
- `agent-test.po_new_entries_after_update`: Expected new PO entries after update (for future use)
- `agent-test.po_fuzzy_entries_after_update`: Expected fuzzy PO entries after update (for future use)

#### Agents

Each agent is defined with a name and a command. Supported agent kinds: `claude`, `gemini`, `codex`, `opencode`, `qwen` (gemini-compatible), `echo` (test agent).

- `cmd`: Command and arguments as a list of strings
- `kind`: Agent type for output parsing (optional; auto-detected from command name if empty)
- `output`: Output format: `default`, `json`, or `stream_json` (optional; `json` enables real-time streaming display)

Placeholders in commands:
- `{{.prompt}}`: Replaced with the actual prompt text
- `{{.source}}`: Replaced with the source file path (PO file)
- `{commit}`: Replaced with the commit ID (default: HEAD)

## Commands

### agent-run update-pot

Update the `po/git.pot` template file using a configured agent.

**Usage:**
```bash
git-po-helper agent-run update-pot [--agent <agent-name>]
```

**Options:**
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)

**Examples:**
```bash
# Use the default agent (if only one is configured)
git-po-helper agent-run update-pot

# Use a specific agent
git-po-helper agent-run update-pot --agent claude
```

**What it does:**
1. Loads configuration from `git-po-helper.yaml`
2. Selects an agent (auto-selects if only one, or uses `--agent` flag)
3. Performs pre-validation (if `pot_entries_before_update` is configured):
   - Counts entries in `po/git.pot`
   - Verifies count matches expected value
4. Executes the agent command with the configured prompt
5. Performs post-validation (if `pot_entries_after_update` is configured):
   - Counts entries in `po/git.pot`
   - Verifies count matches expected value
6. Validates POT file syntax using `msgfmt`

**Success Criteria:**
- Agent command exits with code 0
- `po/git.pot` file exists and is valid
- Pre-validation passes (if configured)
- Post-validation passes (if configured)

### agent-run update-po

Update a specific `po/XX.po` file using a configured agent.

**Usage:**
```bash
git-po-helper agent-run update-po [--agent <agent-name>] [po/XX.po]
```

**Options:**
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)
- `po/XX.po`: Optional PO file path; if omitted, `default_lang_code` is used (e.g., `zh_CN` → `po/zh_CN.po`)

**Examples:**
```bash
# Use default_lang_code to locate PO file
git-po-helper agent-run update-po

# Explicitly specify the PO file
git-po-helper agent-run update-po po/zh_CN.po

# Use a specific agent
git-po-helper agent-run update-po --agent claude po/zh_CN.po
```

**What it does:**
1. Loads configuration from `git-po-helper.yaml`
2. Determines target PO file from CLI argument or `default_lang_code`
3. Selects an agent (auto-selects if only one, or uses `--agent` flag)
4. Performs pre-validation (if `po_entries_before_update` is configured):
   - Counts entries in the target `po/XX.po`
   - Verifies count matches expected value
5. Executes the agent command with the `prompt.update_po` template and `{{.source}}` pointing to the PO file
6. Performs post-validation (if `po_entries_after_update` is configured):
   - Counts entries in the target `po/XX.po`
   - Verifies count matches expected value
7. Validates PO file syntax using `msgfmt`

**Success Criteria:**
- Agent command exits with code 0
- Target `po/XX.po` file exists and is valid
- Pre-validation passes (if configured)
- Post-validation passes (if configured)

### agent-run translate

Translate new (untranslated) and fuzzy entries in a PO file using a configured agent.

**Usage:**
```bash
git-po-helper agent-run translate [--use-local-orchestration] [--agent <agent-name>] [--batch-size <n>] [po/XX.po]
```

**Options:**
- `--use-local-orchestration`: Use local orchestration: agent only translates batch JSON files
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)
- `--batch-size <n>`: Min entries per batch when using `--use-local-orchestration` (default: 50)
- `po/XX.po`: Optional PO file path; if omitted, `default_lang_code` is used

**Examples:**
```bash
# Use default flow (agent receives full PO)
git-po-helper agent-run translate po/zh_CN.po

# Use local orchestration (agent translates batch JSONs only)
git-po-helper agent-run translate --use-local-orchestration po/zh_CN.po

# With custom batch size
git-po-helper agent-run translate --use-local-orchestration --batch-size 30 po/zh_CN.po
```

**Local orchestration mode** uses a separate prompt from `config/prompts/local-orchestration-translation.md`. The agent receives `{{.source}}` (input JSON) and `{{.dest}}` (output JSON) placeholders and must write the translated gettext JSON directly to the output file.

**Success Criteria:**
- Agent command exits with code 0
- All new and fuzzy entries are translated (counts become 0)
- PO file syntax is valid (msgfmt)

### agent-run review

Review translations in a PO file using a configured agent. The agent reviews translations and generates a JSON report with issues and scores.

**Usage:**
```bash
git-po-helper agent-run review [--report <dir>] [--use-local-orchestration] [--agent <agent-name>] [-r range | --commit <commit> | --since <commit>] [[<src>] <target>]
```

**Options:**
- `--use-local-orchestration`: Use local orchestration: extracts to `po/review-input.json`, splits into batches via `po/review-todo.json`, agent reviews each batch and writes `po/review-done.json` (renamed to `po/review-result-<N>.json`), merged to `po/review-result.json`
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)
- `--report <dir>`: Print review report from `<dir>` (same behavior as legacy `agent-run report <dir>`)
- `-r`, `--range <range>`: Revision range: `a..b` (compare a with b), `a..` (compare a with working tree), or `a` (compare a~ with a)
- `--commit <commit>`: Equivalent to `-r <commit>^..<commit>` (review changes in the specified commit)
- `--since <commit>`: Equivalent to `-r <commit>..` (compare commit with working tree)
- `[<src>] <target>`: Zero, one, or two PO file paths. With two files, compare worktree files (revisions not allowed)

**Note:** Exactly one of `--range`, `--commit`, or `--since` may be specified. If none is provided, defaults to reviewing local changes (since HEAD). With no file arguments, the PO file is auto-selected from changed files or `default_lang_code`. When `--report` is used, it cannot be combined with `--since`, `--range`, `--output`, or `--commit`.

**Examples:**
```bash
# Review local changes (auto-select PO file from changed files)
git-po-helper agent-run review

# Review local changes for a specific PO file
git-po-helper agent-run review po/zh_CN.po

# Review changes in a specific commit
git-po-helper agent-run review --commit abc123 po/zh_CN.po

# Review changes since a specific commit (compare commit with worktree)
git-po-helper agent-run review --since def456 po/zh_CN.po

# Compare two commits
git-po-helper agent-run review -r HEAD~..HEAD po/zh_CN.po

# Compare two worktree files
git-po-helper agent-run review po/zh_CN.po po/zh_TW.po

# Use a specific agent
git-po-helper agent-run review --agent claude po/zh_CN.po

# Use default prompt orchestration (agent reviews the prepared input)
git-po-helper agent-run review po/zh_CN.po

# Print review report from po/
git-po-helper agent-run review --report po/
```

**What it does:**
1. Loads configuration from `git-po-helper.yaml`
2. Resolves target PO file(s) from arguments or auto-selects from changed files
3. Selects an agent (auto-selects if only one, or uses `--agent` flag)
4. Records the comparison sources and resolves Git endpoints to fixed commit IDs
5. Writes the bound review input before batching or invoking the agent.
   In prompt orchestration, passes the fixed revisions and the prepared
   input path to the agent, then verifies the input before applying suggestions.
6. Prints the review context, score, and issue statistics from the review artifacts

**Review context**

New reviews store the source information in the top-level `context` field
of `review-input.json`. The file also contains `schema_version` and the usual
gettext fields `header_comment`, `header_meta`, and `entries`.
The immediate report and both report commands show the saved file paths,
range, endpoints, file-related commits, and worktree status where applicable.
The commit list describes changes to the file as a whole. It does not track
the origin of individual translations.

| Mode | Comparison and reported commits |
| --- | --- |
| No revision option | Compares HEAD with the worktree and reports zero commits. |
| `--commit c`, `-r c`, or a range from the first parent to `c` | Compares `c` with its first parent and lists only `c` if the target file changed. For a merge, commits from the other parents are excluded from this list. |
| `-r a..b` | Compares the two commits and lists target-file commits reachable from `b` and excluded from `a`. If `a` is not an ancestor of `b`, the list covers the `b` side of the comparison. |
| `--since a` or `-r a..` | Compares `a` with the worktree and lists target-file commits from `a` to the HEAD recorded at review time. |
| `compare -r ..b` | Compares the worktree with `b` and lists target-file commits reachable from `b` and excluded from the recorded worktree HEAD. |
| Two file arguments | Compares the two worktree files, displays both paths and zero commits, and omits Git endpoints and worktree status. |

For worktree comparisons, `Uncommitted changes` is `yes` if the target
file's actual contents or existence differ from the recorded HEAD. For
example, staging an edit and then restoring the worktree file to HEAD
produces `no`. Changes to other files do not affect this field.
For `compare -r ..b`, the left side records `old_source_digest` and
`worktree_head_commit`, and the right side records `new_revision` and
`head_commit`. If the worktree file is missing and the committed file
exists, comparison treats the worktree catalog as empty and records
its source digest as `missing`.

A report verifies the digest over the gettext fields before showing
the saved context. To report outside Git, copy the input and the result
files and run `git-po-helper agent-run review --report artifacts`.
Reports also read PO and ordinary gettext JSON inputs. When the input
has no embedded context, the report shows `Review context: unavailable`
and reports readable statistics.

For manual review, extract the input to the standard review path.
Once result files are ready, run the report against their directory.

`compare` extracts the catalog and provenance. The `agent-run review`
workflow checks the catalog against the worktree's `po/git.pot` and
saves the findings in `review-result.json` under `precheck`. The report
shows these findings when their SHA-256 digest matches the original
review input bytes. Reviews with only new obsolete entries save a
result with zero entries and no agent issues. For manually reviewed
inputs, `agent-run review --report <dir>` can generate missing checks
when the recorded sources are still available and reproduce the
saved input. It uses the recorded commits and worktree file digests.
If those sources are unavailable or have changed, it still reports
the existing review results.
Local orchestration uses the same report path when resuming a review
with an existing aggregate.

If `agent-run review` skips the authoritative-list check because
`po/git.pot` is missing, run `agent-run review --report <dir>` after the
template becomes available. It retries that check using the template
from the Git worktree containing the review artifacts, and saves the
updated precheck if the original input digest still matches. Reports
outside a worktree continue to use the saved precheck.
Reports defer backfill while a prompt-driven agent is writing the result.
The review directory's `.review-agent.lock` file coordinates these writes
and contains no review data.

```shell
git-po-helper compare --commit <commit> po/XX.po -o po/review-input.json
git-po-helper agent-run review --report po
```

Ordinary `compare` still defaults to PO output. With `--json`, JSON output
includes review context by default, including on stdout. Use `--with-context`
to select JSON explicitly and write a context document even when there are
no changed entries. JSON with context requires an output path without a
`.po` extension. Use `--json --without-context` for plain gettext JSON.

**Resume or start a new review**

The tool publishes the input and context together. After an interruption,
repeat the same request. A matching review resumes with its original
context, and a historical input without context can resume without
acquiring saved attribution.

If the request, sources, or bound input do not match, or other artifacts
remain without a usable input, the tool can stop and ask you to archive
the artifacts. To start fresh, move the whole review set out of the active
directory, including both input and output formats, pending,
todo, done and batch files, and the result and numbered batch results.
Keep the translation files in place.

**Review JSON Format:**
The agent must output a JSON object with the following structure:
```json
{
  "total_entries": 2592,
  "issues": [
    {
      "msgid": "commit",
      "msgstr": ["承诺"],
      "score": 0,
      "description": "术语错误：'commit'应译为'提交'",
      "suggest_msgstr": ["提交"]
    },
    {
      "msgid": "repository",
      "msgstr": ["仓库"],
      "score": 2,
      "description": "一致性问题：其他地方使用'版本库'",
      "suggest_msgstr": ["版本库"]
    }
  ]
}
```

**Scoring Model:**
- Each entry has a maximum of 3 points
- Critical issues (must fix) = 0 points
- Minor issues (needs adjustment) = 2 points
- Perfect entries = 3 points
- Final score = (total_score / (total_entries * 3)) * 100

**Success Criteria:**
- Agent command exits with code 0
- Agent output contains valid JSON matching `ReviewJSONResult` structure
- The review results are successfully saved to `review-result.json` or numbered batch result files
- PO file exists and is valid

**Output:**
The command displays:
- Review score (0-100)
- Total entries reviewed
- Number of issues found (broken down by score: critical, minor, perfect)
- Path to saved JSON file

### agent-run report

Report aggregated review statistics from batch or single review JSON. This is a legacy command and is deprecated; use `agent-run review --report <dir>` instead. When multiple batch JSON files exist (e.g. `po/review-result-*.json`), they are aggregated; otherwise the single review JSON is used.

**Usage:**
```bash
git-po-helper agent-run report [path]
```

**Options:**
- `path`: Base path for review files (default: `po/review`). Uses `review-input.json` (preferred) or `review-input.po` for total count, `review-result.json` for output, and writes applied suggestions to `review-output.json` or `review-output.po` (matching input). If any files match `po/review-result-*.json`, they are loaded and aggregated; otherwise `po/review-result.json` is used.

**Examples:**
```bash
# Report from default path (po/review)
git-po-helper agent-run report

# Report from a specific path
git-po-helper agent-run report po/review
git-po-helper agent-run report po/review-result.json
```

**Output:**
- Review JSON path
- Total entries
- Issues found (count)
- Review score (0-100)
- Critical (P0), Major (P1), Minor (P2), Perfect (no issue) counts

### agent-run parse-log

Parse an agent JSONL log file and display formatted output. Auto-detects format (Claude, Codex, OpenCode, Gemini/Qwen) and displays with type-specific icons.

**Usage:**
```bash
git-po-helper agent-run parse-log [log-file]
```

**Options:**
- `log-file`: Path to JSONL file (default: `/tmp/claude.log.jsonl`)

**Display icons:**
- 🤔 thinking content
- 🤖 text content
- 🔧 tool_use content (tool name and input)
- 💬 user/tool_result (raw size)
- ❓ unknown type

**Examples:**
```bash
# Parse default log file
git-po-helper agent-run parse-log

# Parse specific log file
git-po-helper agent-run parse-log /tmp/claude.log.jsonl
git-po-helper agent-run parse-log /tmp/qwen.log.jsonl
```

### agent-test update-pot

Test the `update-pot` operation multiple times and calculate an average score.

**Usage:**
```bash
git-po-helper agent-test update-pot [--agent <agent-name>] [--runs <n>]
```

**Options:**
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)
- `--runs <n>`: Number of test runs (default: 3, or from config file)

**Examples:**
```bash
# Run tests with default agent
git-po-helper agent-test update-pot

# Run 10 tests with a specific agent
git-po-helper agent-test update-pot --agent claude --runs 10
```

**What it does:**
1. Loads configuration from `git-po-helper.yaml`
2. Determines number of runs (from `--runs` flag, config file, or default to 3)
3. For each run:
   - Performs pre-validation (if configured)
   - Executes agent command (if pre-validation passed)
   - Performs post-validation (if configured)
   - Scores the run (100 for success, 0 for failure)
4. Calculates average score across all runs
5. Displays detailed results including validation status

**Scoring:**
- **If validation is configured**: Score based on validation results
  - Pre-validation failure: Score = 0 (agent not executed)
  - Post-validation failure: Score = 0 (even if agent succeeded)
  - Both validations pass: Score = 100
- **If validation is not configured**: Score based on agent exit code
  - Agent succeeds (exit code 0): Score = 100
  - Agent fails (non-zero exit code): Score = 0

**Output:**
The command displays:
- Individual run results with validation status
- Success/failure counts
- Average score
- Entry count validation results (if configured)

### agent-test update-po

Test the `update-po` operation multiple times and calculate an average score.

**Usage:**
```bash
git-po-helper agent-test update-po [--agent <agent-name>] [--runs <n>] [po/XX.po]
```

**Options:**
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)
- `--runs <n>`: Number of test runs (default: 3, or from config file)
- `po/XX.po`: Optional PO file path; if omitted, `default_lang_code` is used (e.g., `zh_CN` → `po/zh_CN.po`)

**Examples:**
```bash
# Run tests using default_lang_code to locate PO file
git-po-helper agent-test update-po

# Run tests for a specific PO file
git-po-helper agent-test update-po po/zh_CN.po

# Run 10 tests with a specific agent and PO file
git-po-helper agent-test update-po --agent claude --runs 10 po/zh_CN.po
```

**What it does:**
1. Loads configuration from `git-po-helper.yaml`
2. Determines number of runs (from `--runs` flag, config file, or default to 3)
3. For each run:
   - Restores `po/` directory to `HEAD` for a clean state
   - Calls `agent-run update-po` logic via `RunAgentUpdatePo`
   - Applies PO entry-count validation (if `po_entries_before_update` / `po_entries_after_update` are configured)
   - Scores the run (100 for success, 0 for failure)
4. Calculates average score across all runs
5. Displays detailed results including validation status and entry counts

**Scoring:**
- **With validation enabled**: Score is 0 if any enabled validation fails, otherwise 100
- **With validation disabled**: Score is 100 if agent command and PO syntax validation succeed, otherwise 0

**Output:**
The command displays:
- Individual run results with validation and agent execution status
- Success/failure counts
- Average score
- Entry count validation results (if configured)

### agent-test translate

Test the `translate` operation multiple times and calculate an average score.

**Usage:**
```bash
git-po-helper agent-test translate [--use-local-orchestration] [--agent <agent-name>] [--runs <n>] [--batch-size <n>] [po/XX.po]
```

**Options:**
- `--use-local-orchestration`: Use local orchestration (same as agent-run translate)
- `--agent <agent-name>`: Specify which agent to use (required if multiple agents are configured)
- `--runs <n>`: Number of test runs (default: 3, or from config file)
- `--batch-size <n>`: Min entries per batch when using `--use-local-orchestration` (default: 50)
- `po/XX.po`: Optional PO file path; if omitted, `default_lang_code` is used

**Examples:**
```bash
# Run 3 tests using default flow
git-po-helper agent-test translate po/zh_CN.po

# Run tests with local orchestration
git-po-helper agent-test translate --use-local-orchestration po/zh_CN.po

# Run 10 tests with a specific agent
git-po-helper agent-test translate --agent claude --runs 10 po/zh_CN.po
```

### agent-test review

Test the `review` operation multiple times. Aggregation uses successful
runs that passed post-check and requires matching fixed endpoints, source
digests, and original input digests. For each msgid it keeps the lowest
score across those runs.

**Usage:**
```bash
git-po-helper agent-test review [--use-local-orchestration] [--agent <agent-name>] [--runs <n>] [-r range | --commit <commit> | --since <commit>] [[<src>] <target>]
```

**Options:**
- `--use-local-orchestration`: Use local orchestration (same as agent-run review)
- `--runs <n>`: Number of test runs (default: 3, or from config file)
- `-r`, `--range <range>`: Revision range (same as agent-run review)
- `--commit <commit>`: Review changes in the specified commit
- `--since <commit>`: Review changes since the specified commit
- `[<src>] <target>`: Zero, one, or two PO file paths (same as agent-run review)

**Note:** Exactly one of `--range`, `--commit`, or `--since` may be specified. If none is provided, defaults to reviewing local changes (since HEAD).

**Examples:**
```bash
# Run tests (auto-select PO file)
git-po-helper agent-test review

# Run tests for a specific PO file
git-po-helper agent-test review po/zh_CN.po

# Run 10 tests with a specific agent
git-po-helper agent-test review --agent claude --runs 10 po/zh_CN.po

# Run tests reviewing changes since a specific commit
git-po-helper agent-test review --since abc123 po/zh_CN.po
```

**What it does:**
1. Loads configuration from `git-po-helper.yaml`
2. Determines number of runs (from `--runs` flag, config file, or default to 3)
3. For each run:
   - Calls `agent-run review` logic
   - Saves the input, context, and statistics of each run that passes post-check
4. Verifies that all successful runs used the same sources and input
5. Archives the current artifacts, restores the matching input and context,
   and writes the aggregated `review-result.json`
6. Displays results:
   - Individual run scores (in parentheses)
   - Aggregated score (used as final)
   - Summary statistics

**Scoring:**
- Each run produces a JSON with review results
- Aggregated score: for each msgid, take the minimum score across runs
- Final score = calculated from aggregated JSON
- Output format matches other agent-test subcommands

**Output:**
The command displays:
- Individual run results with score
- Aggregated score (final)
- Summary statistics (total runs, successful runs, failed runs)

## Entry Count Validation

Entry count validation is a critical feature for ensuring agents update files correctly. Validation can be enabled or disabled per stage.

### Validation Rules

1. **Null or Zero Values**: If a validation field is `null` or `0`, validation is **disabled** for that stage.

2. **Non-Zero Values**: If a validation field has a non-zero value, validation is **enabled** and the system will:
   - Count entries in `po/git.pot` at the specified stage
   - Compare the actual count with the expected value
   - Mark the operation as failed (score = 0) if counts don't match
   - Mark the operation as successful (score = 100) if counts match

### Pre-Validation (Before Agent Execution)

**When**: `pot_entries_before_update` is configured (not null and not 0)

**Process**:
1. Count entries in `po/git.pot` before agent execution
2. Compare with `pot_entries_before_update`
3. If mismatch: Return error immediately, do not execute agent (score = 0)
4. If match: Continue to agent execution

**Use Case**: Ensures the POT file is in the expected state before the agent runs.

### Post-Validation (After Agent Execution)

**When**: `pot_entries_after_update` is configured (not null and not 0)

**Process**:
1. Execute agent command (if pre-validation passed or was disabled)
2. Count entries in `po/git.pot` after agent execution
3. Compare with `pot_entries_after_update`
4. If mismatch: Mark as failed (score = 0)
5. If match: Mark as successful (score = 100)

**Use Case**: Verifies that the agent correctly updated the POT file with the expected number of entries.

### Example Scenarios

**Scenario 1: Both validations enabled**
```yaml
agent-test:
  pot_entries_before_update: 5000
  pot_entries_after_update: 5100
```
- Before agent: Verify 5000 entries (fail if not)
- After agent: Verify 5100 entries (fail if not)
- Success only if both match

**Scenario 2: Only post-validation enabled**
```yaml
agent-test:
  pot_entries_before_update: null
  pot_entries_after_update: 5100
```
- Before agent: No validation
- After agent: Verify 5100 entries (fail if not)

**Scenario 3: Validation disabled**
```yaml
agent-test:
  pot_entries_before_update: null
  pot_entries_after_update: null
```
- No entry count validation
- Scoring based on agent exit code only

## Error Handling

All commands provide clear error messages with actionable hints:

- **Configuration errors**: Include file location hints
- **Agent selection errors**: List available agents
- **Validation errors**: Show expected vs actual values
- **File operation errors**: Include file paths and suggestions
- **Command execution errors**: Include exit codes and stderr output

## Agent Output Display

When agents use `output: json` (stream-json), the command displays real-time output with type-specific icons:

- 🤔 thinking content
- 🤖 text content
- 🔧 tool_use content (command/tool name; long commands truncated to first 128 + last 32 chars)
- 💬 user/tool_result (size only)
- ❓ unknown type

Multi-line output is indented (3 spaces for lines 2+) and wrapped at 99 characters at word boundaries.

## Logging

The commands use structured logging with different levels:

- **Debug logs**: Detailed information for troubleshooting (use `-v` flag)
- **Info logs**: Important operations and success messages
- **Error logs**: Error information with context
- **Warning logs**: Non-fatal issues (e.g., syntax validation failures)

Use the `-v` (verbose) flag to see debug logs, or `-q` (quiet) flag to suppress non-error messages.

## Examples

### Basic Setup

1. Create `git-po-helper.yaml` in your repository root:

```yaml
prompt:
  update_pot: "update po/git.pot according to po/README.md"
agents:
  my-agent:
    cmd: ["my-agent", "--prompt", "{{.prompt}}"]
```

2. Run the agent:

```bash
git-po-helper agent-run update-pot --agent my-agent
```

### Testing with Validation

1. Configure validation in `git-po-helper.yaml`:

```yaml
prompt:
  update_pot: "update po/git.pot according to po/README.md"
agent-test:
  runs: 1
  pot_entries_before_update: 5000
  pot_entries_after_update: 5100
agents:
  my-agent:
    cmd: ["my-agent", "--prompt", "{{.prompt}}"]
```

2. Run tests:

```bash
git-po-helper agent-test update-pot --agent my-agent
```

## Troubleshooting

### "no agents configured"

**Problem**: No agents are defined in the configuration file.

**Solution**: Add at least one agent to `git-po-helper.yaml` in the `agents` section.

### "multiple agents configured, please specify --agent"

**Problem**: Multiple agents are configured but no agent was specified.

**Solution**: Use the `--agent` flag to specify which agent to use, or configure only one agent.

### "agent 'X' not found in configuration"

**Problem**: The specified agent name doesn't exist in the configuration.

**Solution**: Check the `agents` section in `git-po-helper.yaml` for available agent names.

### "pre-validation failed" or "post-validation failed"

**Problem**: Entry count validation failed.

**Solution**:
- Check that the POT file exists and has the expected number of entries
- Adjust the validation values in `git-po-helper.yaml` if needed
- Disable validation by setting values to `null` or `0` if you don't want validation

### "POT file validation failed"

**Problem**: The POT file has syntax errors.

**Solution**:
- Check the POT file syntax using `msgfmt --check-format po/git.pot`
- Fix any syntax errors reported
- Ensure the agent command correctly updates the POT file

## See Also

- [Design Document](design/agent-run-update-pot.md) - Detailed design and implementation notes
- [Main README](../README.md) - General git-po-helper documentation
