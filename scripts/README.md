# GitHub PR maintenance

Use Python 3.11 or newer and GitHub CLI authenticated with
`gh auth login --hostname github.com`. Read operations need repository
access. Changing PR state and posting comments require write access.
Checking workflow runs also requires Actions read access.

Edit `repository` in the adjacent `github.toml` to target another
`owner/repo`. A missing file or key selects `git-l10n/git-po`, regardless
of your working directory. Keep credentials out of this file.

Each gh invocation has a 15 second timeout or less if a polling deadline
is near. A timed-out write may already have succeeded. Inspect the PR
before repeating a command. Diagnostics omit response bodies and secrets.

Closing a PR leaves an event in its history. Recovery verifies the open
state after every reopen attempt, retrying up to three times after 1, 2
and 4 seconds. Ctrl+C is deferred during cleanup and exits with code 130.
After a forced termination, network outage or loss of permissions,
check the PR manually. If still closed and unmerged, restore access and
run `gh pr reopen NUMBER --repo OWNER/REPO`.

## Layout and offline tests

The three `pr-*.py` commands and `github.toml` live directly under
`scripts/`. Run the commands by path from any directory. No package
installation or `PYTHONPATH` setting is required.

The `pr_tools/` package contains configuration and GitHub API calls
(`common.py`), workflow verification (`actions.py`), PR recovery
(`restore.py`) and comment matching (`duplicates.py`). Tests live in
`tests/`. Run the suite or one test module from the repository root
without installing development dependencies.

```sh
python3 -m unittest discover -s scripts
python3 -m unittest discover -s scripts -p 'test_duplicates.py'
```

## Development checks

Install Ruff in a virtual environment and run the checks from the root.

```sh
python3 -m venv .venv
source .venv/bin/activate
python3 -m pip install -r scripts/requirements-dev.txt
make py-fmt
make py-test
```

`make py-fmt` applies safe lint fixes and formats files under `scripts/`.
Review the diff before committing. CI runs `make py-test`, which combines
`make py-lint` (lint and format checks) and `make py-ut` (offline tests)
without rewriting sources. Override `PYTHON` or `RUFF` on the make command
line to select a different executable. Keep the Ruff version in
`requirements-dev.txt` and `ruff.toml` in sync.

## List open pull requests

Run `python3 scripts/pr-list.py` to print each PR number and title
separated by a tab. Add `-q` for one number per line. Both modes include
drafts and all base branches in API order. Output stays empty if there
are no open PRs or if a page fails. Check the exit status before using
the results.

## Preview, check or trigger localization runs

Running `python3 scripts/pr-trigger.py 42 43` now only previews the
operation. **Update unattended jobs** to use
`python3 scripts/pr-trigger.py --trigger --yes 42 43`. The `--yes` flag
requires `--trigger` and skips only the prompt. Spell out each option.

Use `python3 scripts/pr-trigger.py --check 42 43` for a read-only history
report on stdout. Preview reads only the PR, including its advertised
base and head commits. It does not check workflow availability. History uses only the
first 100 `pull_request_target` runs for the workflow. A missing match
means NOT-FOUND in a complete window or UNKNOWN in a truncated one.

Match the source repository, branch and head SHA. When GitHub supplies
a PR association, also check the PR number and reject conflicting links.
The history report displays the PR's current `base.sha` as Master and
the linked base SHA as Run base when available. A missing or different
historical base SHA does not invalidate a match. To build again after
master moves, use `--trigger --no-check`. No logs are downloaded.

`--trigger` and `--trigger --check` check before confirmation, even with
`--yes`. Compare the latest matching run's `created_at` against GitHub's
response Date. A rerun or status update does not restart the window.

Use `--max-age DURATION` with `--check` or `--trigger`. With `--no-check`,
the command validates the duration but ignores it. Preview still rejects
`--max-age`.
The default is 10 minutes (`10`, `10m` or `600s`). Use whole numbers with
at most one lowercase suffix, e.g. `30s`, `2h` or `1d` (86400 seconds).
A run exactly at the limit qualifies.

`--max-age 0` (also `0s`, `0m`, `0h` or `0d`) ignores creation time,
including missing timestamps. It still checks identity, commits and state
within the first 100 runs. An old source match can suppress a needed build
after master changes. Use `--no-check` to bypass history entirely.

| Result | Action |
| --- | --- |
| RECENT (SUCCESS without an age limit), IN-PROGRESS or QUEUED within the limit | Skip and print the reason and link |
| FAILED within the limit | Skip even when the workflow reported a failure |
| TIMED-OUT or CANCELLED | Allow a new trigger |
| EXPIRED (older than the limit, even if still running) | Allow a new trigger |
| OUTDATED (linked head SHA differs) or NOT-FOUND | Allow a new trigger |
| UNKNOWN (ambiguous evidence, invalid time or unknown state) | Warn and allow a new trigger |

A failed workflow counts as a completed check because its purpose is to
report problems. In a terminal, `[SKIPPED]` shows the matching run and
its conclusion. `[RETRIGGER]` explains why a previous run allows another
trigger. `[TRIGGER]` means the queried history had no matching run.
A skipped failure counts as skipped in the summary, not as a CLI error.

To force execution without history checks use `--trigger --no-check`.
For the old unattended behavior use
`python3 scripts/pr-trigger.py --trigger --no-check --yes 42 43`.
`--no-check` requires `--trigger` and conflicts with `--check`.
All triggers retain eligibility checks, recovery and new run verification.

Standalone `--check` exits 3 if every PR can be skipped and 0 otherwise.
Successful previews and triggers (including skips) exit 0. Errors or
cancellation exit 1, invalid arguments 2 and interrupts 130. When using
`pr-list.py -q`, filter out PRs targeting branches other than master first.

History checks read the PR, workflow, first page of runs and master ref
in parallel (up to four concurrent GETs). Interactive triggers repeat all four
reads after confirmation. `--yes` needs only one round. Before using any
run as evidence or a sequence cutoff, the script checks every returned
run against the target repository, active workflow ID and
`pull_request_target` event. A mismatch or failed read stops the batch
before this PR can be skipped or closed.

Standalone `--check` shares the workflow, runs and master ref within one
invocation. Each distinct PR is checked in input order against its own
source. Ages use the displayed snapshot time (the runs response Date),
even for a long batch. There is no time-based refresh. New builds may
be missed until the next invocation. Five distinct PRs take eight GETs.
If an eligible PR advertises a different master SHA, the script repeats
all four reads once for that PR and uses the validated snapshot for
subsequent PRs. A second mismatch or an error stops the batch and keeps
earlier output. Triggers never share snapshots between PRs.

For a positive age limit, each checked trigger round asks GitHub for
runs created since the local UTC time minus the limit and an extra
60 seconds. The extra minute guards against clock skew. GitHub's response
Date determines the actual age. If the query misses part of the window
or the date is out of range, the script uses the unfiltered first 100
runs. Standalone `--check` and zero age limits always use that page.

An empty filtered page rules out recent matches only. Before writing,
the script then reads the latest unfiltered run to record its ID, sequence
number and response Date. If that run could be recent, it rechecks the
unfiltered first page. Only an empty unfiltered list gives a sequence
cutoff of zero. Verification after reopening uses its own full window.

Run `python3 scripts/pr-trigger.py --trigger 42 43` to review each PR on
`/dev/tty`. Only `y` or `yes` accepts (case insensitive). Press Enter or
answer `n` to skip just this PR and continue to the next one. Declined
PRs count as skipped, even if all are declined (exit 0). Ctrl+C stops
the batch, as does EOF or an unavailable terminal. After confirmation the script
rechecks eligibility and both tips. A change to the confirmed target
stops the batch before writing to that PR. With history checks enabled,
it also compares workflow IDs and checks for new builds again.

With `--trigger --no-check`, only the PR is fetched before the prompt.
After confirmation (or immediately with `--yes`), four parallel reads
refresh the PR, check that l10n.yml is active, fetch the master ref and
request just the latest run (`per_page=1`). Its ID, number and the
response date establish the cutoff for new runs. Verification after
reopening still reads the full time window.

Preview requires Pull requests read access. History checks and triggers
also require Actions and Contents read access.
Execution also needs PR write permission to close and reopen each open,
unmerged PR once in input order. This triggers a new `pull_request_target`
event. Use an identity allowed to trigger Actions. Duplicate numbers are
ignored. After confirmation the terminal shows the preflight, close,
reopen (including retries), and workflow verification on stderr.
The success report on stdout shows the restored PR state, 12-character
commit IDs, verification mode and run URL. SUCCESS confirms a new run,
not completion or a passing build. Terminal batches summarize triggered,
skipped, failed and unattempted PRs on stderr. Set NO_COLOR to disable color.

In a terminal, `--trigger` shows each PR's history check and confirmation
settings before reading the PR. History checks are enabled by default
and with `--check`. The header shows when `--no-check` skips history or
`--yes` skips confirmation. Both keep the progress and full result.
Both options still verify the restored PR and the new workflow run.
With redirected stdout, successful triggers keep the compact
`#NUMBER master=FULL_SHA MODE URL` format. For only new run URLs, use
`python3 scripts/pr-trigger.py --trigger -q 42 43` (`--quiet`). Skipped
PRs produce no URL. Quiet mode preserves warnings, errors and confirmation.
Use `--yes` separately for unattended execution.

The first failure stops the batch and keeps earlier output. If the PR
was restored but verification failed, inspect Actions before retrying.

Checks require an active `l10n.yml` workflow.
The PR must target master and both tips must stay unchanged across the
reopen. A direct match checks the run's linked PR and base commit.
If GitHub lists no linked PRs, indirect verification requires a unique
new run matching the fork, branch and commit. This cannot prove the
event payload. The run's head SHA identifies the contribution, not master.

Once the PR is confirmed open, the script reads master and the first
page of new runs in parallel. The master check runs once. If it fails
or either tip changed, the script discards even a unique match. After
the baseline passes, the script reads any remaining pages in sequence.
A unique match returns its link even if still queued.

The 60-second deadline includes requests, worker shutdown and waits.
If no run matches, the list shifts during pagination or a run request
encounters a recognized transient network error or HTTP 5xx, the script
waits three seconds and restarts at page one. A timeout, authentication
failure, cancellation, permission error, rate limit,
interrupt, malformed response, ambiguous match or window larger than
1,000 runs stops verification. Verification never changes the PR.

## Read-only timing sample for #978

Two rounds on open, eligible `git-l10n/git-po` PR #978 at helper commit
`268df359a175`. Times in seconds from entry to `main` include real GitHub
GETs. The timer blocked other methods in `common.request`, answered
confirmation immediately and stopped at entry to `close_and_reopen`.
The last column measures completion for preview and check, or time
to the write boundary for triggers. Neither round skipped a trigger.

| Arguments before 978 | GETs per round | Prompt (rounds, mean) | End (rounds, mean) |
| --- | ---: | --- | --- |
| Preview | 1 | — | 1.463, 1.138 (1.301) |
| `--check` | 4 | — | 2.765, 2.504 (2.635) |
| `--trigger` | 9 | 1.168, 1.216 (1.192) | 3.445, 3.364 (3.405) |
| `--trigger --yes` | 5 | — | 2.041, 2.135 (2.088) |
| `--trigger --no-check` | 5 | 1.197, 1.126 (1.162) | 2.403, 2.406 (2.405) |
| `--trigger --no-check --yes` | 4 | — | 1.176, 1.115 (1.146) |

The two history-enabled triggers needed one extra GET per round for
the sequence cutoff. Network latency and recent activity vary. These
samples exclude writes and post-reopen verification, which were tested
offline only.

## Historical run evidence (2026-12-17 UTC)

Read-only sample from `git-l10n/git-po`, newest page only, from run
49983987918 through 48004355595. Repeat with `gh api --method GET` and
the following path (the page moves over time).

```text
repos/git-l10n/git-po/actions/workflows/l10n.yml/runs?event=pull_request_target&per_page=100&page=1
```

Count each run ID once (98 at attempt 1 and two at attempt 2).
A complete link identifies exactly one PR by number with nonempty
`base.ref` and full 40-hex `base.sha` and `head.sha`.

| Run classification | Count |
| --- | ---: |
| Complete link (K) | 0 |
| Empty `pull_requests` array | 100 |
| Incomplete or ambiguous | 0 |
| Total (N) | 100 |

K/N was 0%. **Zero links established an event-time baseline.** No
complete links were available to test whether GitHub refreshes their
SHAs after a branch moves. Report N/A for N = 0. If a required request for
workflow runs or PR details fails, report the audit as blocked.

Two independent spot checks recovered event commits from the same
attempt's setup step. Read `actions/runs/{id}/attempts/{attempt}/logs`
in memory under the repository API path. The workflow at `eb0087de11`
sets `PR_BASE` and `PR_HEAD` from `github.event.pull_request.base.sha`
and `github.event.pull_request.head.sha`. Prefixes below are for display.

| Run / attempt | PR_BASE | PR_HEAD | Linked PRs |
| --- | --- | --- | --- |
| 49983804283 / 1 | eb0087de11 | 3223b31297 | none |
| 49983987918 / 1 | eb0087de11 | 0afd1525a7 | none |

Both sources matched the fork and branch of PR #970. GET `pulls/970`
showed the later head and GET `commits/master` showed the same base.
The later setup recorded the earlier head as `PUSH_BASE`. Using today's
PR would lose that head change. Neither example demonstrated a master
change or allowed comparison against linked SHAs.

The audit found no reliable historical baseline in the list. The
history check above uses a source match as a heuristic when links are
missing. Only the audit used logs. Routine checks use the REST list alone.

## Preview and send a PR comment

Supply a template with `-f FILE` or `--file FILE` and one or more PR
numbers. The script reads the template once and renders it separately for
each distinct PR in input order. Use `-` for stdin.

Preview a UTF-8 template with `python3 scripts/pr-comment.py -f reply.md 42`, or
pipe text with `echo 'Thanks {{author}}!' | python3 scripts/pr-comment.py -f - 42 43`.
Each `{{author}}` becomes the creator's @login. Other text stays unchanged.
The default command reads the PR and prints the rendered text to stdout.
Batch previews label each PR. The command prints a `--send [--no-check]` reminder to stderr
and exits without checking for duplicates or posting.

Run `python3 scripts/pr-comment.py --check -f reply.md 42` to check for duplicates
without posting. Each report starts with `[DUPLICATE]` or `[NO DUPLICATE]`
and the target PR. The count shows how many comments were compared before
the first match or the end of the search. Matches include the existing URL
on stderr and set the final exit status to 3 after checking all PRs.
Other reports go to stdout.

`--send` and `--send --check` both check for duplicates before confirmation,
even with `--yes`. The options `--check` and `--no-check` are mutually exclusive.
A match
prints a warning, score and existing URL on stderr, skips posting and
exits successfully so a batch can continue. A skipped PR produces no stdout.
Use `--send --no-check` to post again after confirmation. Add `--yes` to
skip confirmation too. Both options require `--send`.

The check reads the authenticated account's three most recent conversation
comments on this PR via GitHub GraphQL, paging past other authors.
It excludes inline review comments. An incomplete query blocks posting.
Only the rendered text is compared locally. Preview mode skips this query.

The check reports raw and content similarity for the first match or the
closest candidate. Both scores use Unicode NFKC normalization, case folding
and whitespace folding. The content score also removes introductory email
headers and greetings, Markdown headings and GitHub folding markup, and
reduces linked commit IDs to their labels. Fenced code retains its markup.
If either cleaned text has fewer than 100 characters, only the raw score
counts. Unavailable scores appear as N/A.

Identical normalized comments match. Otherwise, compare overlapping five-character
sequences by weighted Jaccard (sum of minimum counts divided by sum of
maximum counts). The higher score must reach 0.80. Exclude strict excerpts
and compare dotted version sets before removing any headings or links.
Different version sets prevent a match
(including release candidates such as `2.98.0-rc1`, ignoring a leading
`v`). Texts shorter than five characters require normalized equality.

Run `python3 scripts/pr-comment.py --send -f reply.md 42` to review the rendered
comment and target on the terminal. Enter `y` or `yes` to post. Any other
answer, EOF or a missing terminal stops the command with a nonzero exit
status. The prompt uses `/dev/tty` even when reading the template from stdin.

For unattended posting, use `python3 scripts/pr-comment.py --send --yes -f reply.md 42 43`.
Without `--yes`, confirm each new comment separately. Cancellation or an
error stops the batch. Earlier comments remain posted.
`--yes` requires `--send`. Successful posts print the comment URL to stdout.
If posting is interrupted or the
response is unclear, inspect the PR before retrying to avoid duplicates.
