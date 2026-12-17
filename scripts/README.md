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

Run offline tests from the repository root with
`python3 -m unittest discover -s scripts`.

## List open pull requests

Run `python3 scripts/pr-list.py` to print each PR number and title
separated by a tab. Add `-q` for one number per line. Both modes include
drafts and all base branches in API order. Output stays empty if there
are no open PRs or if a page fails. Check the exit status before using
the results.

## Checking a new localization run

Run `python3 scripts/pr-trigger.py 42 43` to close and reopen each open,
unmerged PR once in input order. This triggers a new `pull_request_target`
event. Use an identity allowed to trigger Actions. Duplicate numbers are
ignored. Each successful line gives the PR number, master SHA, verification
mode and run URL. This confirms neither completion nor a passing build.
The first failure stops the batch and keeps earlier output. If the PR
was restored but verification failed, inspect Actions before retrying.

Checks require an active `l10n.yml` workflow and Contents read access.
The PR must target master and both tips must stay unchanged across the
reopen. A direct match checks the run's linked PR and base commit.
If GitHub lists no linked PRs, indirect verification requires a unique
new run matching the fork, branch and commit. This cannot prove the
event payload. The run's head SHA identifies the contribution, not master.

Verification starts as soon as the PR is confirmed open. The master
check, requests and waits share a 60-second deadline. Checks repeat
after three seconds, reading all pages in the time window. A unique
match returns its link even if still queued. Incomplete or ambiguous
results cannot confirm a run. Verification never changes the PR.

## Preview and send a PR comment

Preview a UTF-8 template with `python3 scripts/pr-comment.py 42 reply.md`, or
pipe text with `echo 'Thanks {{author}}!' | python3 scripts/pr-comment.py 42 -`.
Each `{{author}}` becomes the creator's @login. Other text stays unchanged.
The default command reads the PR and prints the rendered text to stdout.
It identifies the target on stderr and does not post anything.

Run `python3 scripts/pr-comment.py --send 42 reply.md` to review the rendered
comment and target on the terminal. Enter `y` or `yes` to post. Any other
answer, EOF or a missing terminal stops the command with a nonzero exit
status. The prompt uses `/dev/tty` even when reading the template from stdin.

For unattended posting, use `python3 scripts/pr-comment.py --send --yes 42 reply.md`.
`--yes` requires `--send`. Successful posts print the comment URL to stdout.
If posting is interrupted or the
response is unclear, inspect the PR before retrying to avoid duplicates.
