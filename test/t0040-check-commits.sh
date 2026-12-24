#!/bin/sh

test_description="test git-po-helper check-commits"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

# Range coverage lines are asserted in t0057. Strip them so commit-message
# fixtures stay focused on the diagnostics those tests already compare.
stable_commit_output () {
	make_user_friendly_and_stable_output |
	sed -e "/^INFO: Range history: /d" \
		-e "/^INFO: Range final changes: /d" \
		-e "/^INFO: Range coverage: /d"
}

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	test -f workdir/po/git.pot
'

test_expect_success "new commit with changes outside of po/" '
	(
		cd workdir &&
		echo A >po/A.txt &&
		echo B >po/B.txt &&
		echo C >C.txt &&
		git add -A &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: commit with changes outside of po/

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit -F .git/commit-message
	) &&

	test_expect_code 1 env -u GITHUB_ACTIONS -u GITHUB_EVENT_NAME git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-\EOF &&
	ERROR: tree.path-denied history <OID> "C.txt" (000000 -> 100644): outside allowed paths (po/ and .github/workflows/l10n.yml)
	WARNING: tree.review-required history <OID> "po/A.txt" (000000 -> 100644): non-catalog change requires review
	WARNING: tree.review-required history <OID> "po/B.txt" (000000 -> 100644): non-catalog change requires review
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	INFO: checking commits: 0 passed, 1 failed.
	ERROR: tree.path-denied final <OID> "C.txt" (000000 -> 100644): outside allowed paths (po/ and .github/workflows/l10n.yml)
	WARNING: tree.review-required final <OID> "po/A.txt" (000000 -> 100644): non-catalog change requires review
	WARNING: tree.review-required final <OID> "po/B.txt" (000000 -> 100644): non-catalog change requires review
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "new commit with unsupported hidden meta fields" '
	(
		cd workdir &&
		echo AA >po/A.txt &&
		echo BB >po/B.txt &&
		git add -u &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: commit with hidden meta fields

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta &&
		perl -pe "s#^(committer .*)#\1\nnote: i am a hacker#;
		          s#(^committer .*)#\1\nnote: happy coding#" \
		     <.git/commit-meta >.git/commit-hacked-meta &&

		cid=$(git hash-object -w -t commit .git/commit-hacked-meta) &&
		git update-ref refs/heads/master $cid
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	ERROR: commit <OID>: unknown commit header: note: happy coding
	ERROR: commit <OID>: unknown commit header: note: i am a hacker
	WARNING: tree.review-required history <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required history <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	INFO: checking commits: 0 passed, 1 failed.
	WARNING: tree.review-required final <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required final <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "new commits with datetime in the future" '
	(
		cd workdir &&
		echo AAA >po/A.txt &&
		git add -u &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: 1 hour ahead in the future

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta &&
		future=$(($(date -u +"%s")+3600)) &&
		sed -e "s/^author .*/author Author <author@example.com> $future +0000/" \
		    -e "s/^committer .*/committer Author <author@example.com> $future +0000/" \
			<.git/commit-meta >.git/commit-hacked-meta &&

		cid=$(git hash-object -w -t commit .git/commit-hacked-meta) &&
		git update-ref refs/heads/master $cid
	) &&
	(
		cd workdir &&
		echo BBB >po/B.txt &&
		git add -u &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: 5 minutes ahead in the future

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta &&
		future=$(($(date -u +"%s")+300)) &&
		sed -e "s/^author .*/author Author <author@example.com> $future +0000/" \
		    -e "s/^committer .*/committer Author <author@example.com> $future +0000/" \
			<.git/commit-meta >.git/commit-hacked-meta &&

		cid=$(git hash-object -w -t commit .git/commit-hacked-meta) &&
		git update-ref refs/heads/master $cid
	)
'

test_expect_success "show errors of commit-date drift" '
	# CI sets GITHUB_ACTIONS; then GitHubActionEvent() is non-empty and future dates within
	# 15 minutes are allowed. Drop those vars so both drifted commits fail like a local run.
	test_must_fail env -u GITHUB_ACTIONS -u GITHUB_EVENT_NAME git -C workdir $HELPER \
		check-commits $POT_NO HEAD~2..HEAD >out 2>&1 &&
	stable_commit_output <out |
		sed -e "s/in the future, .* from now/in the future, XX from now/g" >actual &&

	cat >expect <<-EOF &&
	WARNING: tree.review-required history <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	❌ Author and committer
	 ERROR commit <OID>: bad author date: date is in the future, XX from now
	 ERROR commit <OID>: bad committer date: date is in the future, XX from now
	 Possible cause: An incorrect clock or an explicitly set date.
	 Fix: Check the clock and recorded dates.
	 git show --no-patch --format=fuller <OID>
	WARNING: tree.review-required history <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	❌ Author and committer
	 ERROR commit <OID>: bad author date: date is in the future, XX from now
	 ERROR commit <OID>: bad committer date: date is in the future, XX from now
	 Possible cause: An incorrect clock or an explicitly set date.
	 Fix: Check the clock and recorded dates.
	 git show --no-patch --format=fuller <OID>
	INFO: checking commits: 0 passed, 2 failed.
	WARNING: tree.review-required final <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required final <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "suppress errors of commit-date drift for github actions" '
	test_must_fail git -C workdir $HELPER --github-action-event=pull_request_target \
		check-commits $POT_NO HEAD~2..HEAD >out 2>&1 &&
	stable_commit_output <out |
		sed -e "s/in the future, .* from now/in the future, XX from now/g" >actual &&

	cat >expect <<-EOF &&
	WARNING: tree.review-required history <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required history <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	❌ Author and committer
	 ERROR commit <OID>: bad author date: date is in the future, XX from now
	 ERROR commit <OID>: bad committer date: date is in the future, XX from now
	 Possible cause: An incorrect clock or an explicitly set date.
	 Fix: Check the clock and recorded dates.
	 git show --no-patch --format=fuller <OID>
	INFO: checking commits: 1 passed, 1 failed.
	WARNING: tree.review-required final <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required final <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

personal_email_advice () {
	cat <<-\EOF
	 Fix: Amend your commit with a reachable public email address. Preserve other authors.
	 Check and set your email for future commits:
	 git config --show-origin --get user.email
	 git config user.email "you@example.com"
	 If you authored and committed the latest change, verify your identity
	 and staged changes before running:
	 git commit --amend --reset-author --no-edit
	 For earlier commits, use edit in interactive rebase. Check Signed-off-by separately.
	EOF
}

test_expect_success "new commit with bad email address" '
	(
		cd workdir &&
		echo AAAA >po/A.txt &&
		echo BBBB >po/B.txt &&
		git add -u &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: commit with bad email address

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta &&
		sed -e "s/^author .*/author Jiang Xin <worldhello.net AT gmail.com> 1112911993 +0800/" \
			-e "s/^committer .*/committer    <worldhello.net@gmail.com> 1112911993 +0800/" \
			<.git/commit-meta >.git/commit-hacked-meta &&

		cid=$(git hash-object -w -t commit .git/commit-hacked-meta) &&
		git update-ref refs/heads/master $cid
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	WARNING: tree.review-required history <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required history <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	❌ Author and committer
	 ERROR commit <OID>: bad format for author field: Jiang Xin <worldhello.net AT gmail.com> 1112911993 +0800
	 Expected: Name <email> timestamp timezone
	 ERROR commit <OID>: bad format for committer field: <worldhello.net@gmail.com> 1112911993 +0800
	 Expected: Name <email> timestamp timezone
	EOF
	personal_email_advice >>expect &&
	cat >>expect <<-\EOF &&
	INFO: checking commits: 0 passed, 1 failed.
	WARNING: tree.review-required final <OID> "po/A.txt" (100644 -> 100644): non-catalog change requires review
	WARNING: tree.review-required final <OID> "po/B.txt" (100644 -> 100644): non-catalog change requires review
	❌ Result: FAILED
	EOF
	test_cmp expect actual
'

test_expect_success "too many commits to check" '
	test_expect_code 2 env MAX_COMMITS=1 git -C workdir $HELPER \
		check-commits $POT_NO >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-\EOF &&
	ERROR: Incomplete range coverage: 5 commits exceed MAX_COMMITS=1; increase the limit and retry
	❌ Result: INCOMPLETE
	EOF

	test_cmp expect actual
'

test_expect_success "force skips the prompt but keeps the limit" '
	test_expect_code 2 env MAX_COMMITS=1 git -C workdir $HELPER \
		check-commits $POT_NO --force >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-\EOF &&
	ERROR: Incomplete range coverage: 5 commits exceed MAX_COMMITS=1; increase the limit and retry
	❌ Result: INCOMPLETE
	EOF

	test_cmp expect actual
'

test_expect_success "commit limits and early stops count each skipped commit once" '
	git init limits &&
	for n in 1 2 3 4 5
	do
		git -C limits commit --allow-empty -s -m "l10n: check $n" || return 1
	done &&
	for force in "" --force
	do
		for mode in "" -q -qq -v
		do
			MAX_COMMITS=1 git -C limits $HELPER check-commits $POT_NO $force $mode HEAD >report 2>err &&
			test_must_be_empty err &&
			case "$mode" in
			-qq) test_grep ! -E "Commit limit|MAX_COMMITS|skipping 4" report ;;
			-q) test_grep "skipping 4" report && test_grep ! "Increase MAX_COMMITS" report ;;
			*) test_grep "skipping 4" report && test_grep "1 passed, 0 failed, 4 skipped" report ;;
			esac || return 1
		done
	done &&
	for limit in 0 -1
	do
		test_expect_code 2 env MAX_COMMITS=$limit git -C limits $HELPER check-commits $POT_NO -qq HEAD >out 2>err &&
		test_grep "ERROR .*MAX_COMMITS must be positive (got $limit)" err &&
		test_grep "^  *Fix: Unset MAX_COMMITS" err || return 1
	done &&
	MAX_COMMITS=5 git -C limits $HELPER check-commits $POT_NO HEAD >report 2>err &&
	test_grep "checking commits: 5 passed" report &&
	test_grep ! -E "Commit limit|MAX_COMMITS|skipping" report &&
	echo x >limits/other &&
	git -C limits add other &&
	git -C limits commit -s -m "l10n: outside" &&
	test_expect_code 2 env MAX_COMMITS=3 GITHUB_ACTIONS=true GITHUB_EVENT_NAME=pull_request git -C limits $HELPER check-commits $POT_NO HEAD~5..HEAD >out 2>&1 &&
	test_grep "exceed MAX_COMMITS=3" out &&
	test_grep ! "skipping 2 due to this limit" out
'

test_expect_success "subject width selects only the highest matching band" '
	git init subjects &&
	(
		cd subjects &&
		git commit --allow-empty -s -m "l10n: base" &&
		for width in 50 51 64 65 72 73
		do
			code=0 &&
			case $width in
			50) percent= ;;
			51|64) percent=63 ;;
			65|72) percent=90 ;;
			73) percent=98 code=1 ;;
			esac &&
			git commit --allow-empty -s -m "$(printf "l10n: %0*d" "$((width-6))" 0)" &&
			test_expect_code "$code" git $HELPER check-commits -qq $POT_NO HEAD~1..HEAD >report &&
			if test -n "$percent"
			then
				test 1 = "$(grep -c "Commit subject" report)" &&
				test_grep "About $percent%" report
			else
				test_grep ! "Commit subject" report
			fi || return 1
		done
	)
'

test_expect_success "long subject, exceed hard limit" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: this subject has too many chracters, which is greater than threshold

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: subject is too long (74 > 72)
	 Subject: l10n: this ...
	 Reason: Long subjects make commit history harder to scan.
	 About 98% of commits have subjects shorter than 72 characters.
	 Fix: Shorten the subject to 72 characters or fewer. Prefer 50 and move details into the body.
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "long subject, exceed soft limit" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: the subject of a commit has length between 50 and 62

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	⚠️ Commit subject
	 WARNING commit <OID>: subject length 58 > 50
	 Reason: Long subjects make commit history harder to scan.
	 About 63% of commits have subjects shorter than 50 characters.
	 Fix: Consider shortening the subject to 50 characters or fewer.
	INFO: checking commits: 1 passed.
	✅ Result: PASSED WITH WARNINGS
	EOF

	test_cmp expect actual
'

test_expect_success "no empty line between subject and body" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: no blank line between subject and body
		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: no blank line between subject and body of commit message
	 Fix: Separate the subject and body with one blank line.
	 Example:
	 l10n: zh_CN: update translation

	 Update translations for the new release.
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "no l10n prefix in subject" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		test: no l10n prefix in subject

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: subject ("test: no ...") does not have prefix "l10n:"
	 Fix: Start with lowercase "l10n:" followed by an ASCII space.
	 Example: l10n: zh_CN: update translation
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "non-ascii characters in subject" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: update translation for zh_CN (简体中文)

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: subject has non-ascii character "简"
	 Fix: Use only printable ASCII characters in the subject.
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "subject end with period" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: subject should not end with period.

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: subject should not end with period
	 Fix: Remove the final period.
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "empty commit log" '
	(
		cd workdir &&
		test_tick &&
		git commit --allow-empty -m "remove this line" &&
		git cat-file commit HEAD >.git/commit-meta &&
		sed -e "/^remove this line/ d" <.git/commit-meta \
			>.git/commit-hacked-meta &&

		cid=$(git hash-object -w -t commit .git/commit-hacked-meta) &&
		git update-ref refs/heads/master $cid
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: do not have any commit message
	 Fix: Write a subject describing the change.
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

missing_signoff_advice () {
	cat <<-\EOF
	 Reason: Signing off certifies your contribution under the Developer Certificate of Origin (DCO).
	 Fix: Add your own Signed-off-by trailer in the final block after a blank line.
	 Example: Signed-off-by: Your Name <you@example.com>
	 Note: Sign only for yourself and only if you can certify the contribution.
	 For a new commit:
	 git commit -s
	 For your own latest commit, check your identity and staged changes first:
	 git commit --amend -s --no-edit
	 For earlier commits, use edit in an interactive rebase.
	 See: https://github.com/git/git/blob/master/Documentation/SubmittingPatches
	EOF
}

test_expect_success "oneline commit message" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: one line commit message (test)
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit message body
	 ERROR commit <OID>: empty body of the commit message, no s-o-b signature
	$(missing_signoff_advice)
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "no s-o-b signature (has body message, but no s-o-b)" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: no s-o-b signature

		This is body of commit log.
		more commit log message...
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit message body
	 ERROR commit <OID>: cannot find "Signed-off-by:" signature
	$(missing_signoff_advice)
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "no s-o-b signature (has body message, no s-o-b, but has other signature)" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: no s-o-b signature

		This is body of commit log.
		more commit log message...

		Reported-by: reporter <reporter@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit message body
	 ERROR commit <OID>: cannot find "Signed-off-by:" signature
	$(missing_signoff_advice)
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "has s-o-b signature (only s-o-b, no body message)" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: has s-o-b signature

		Signed-off-by: author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	git -C workdir $HELPER check-commits $POT_NO HEAD~..HEAD
'

test_expect_success "has s-o-b signature (only s-o-b and other signature, no body message)" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: has s-o-b signature

		Signed-off-by: author <author@example.com>
		Reported-by: Reporter <reporter@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	git -C workdir $HELPER check-commits $POT_NO HEAD~..HEAD
'

test_expect_success "has s-o-b signature (have s-o-b and other signature)" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: has s-o-b signature

		This is body of commit log.
		more commit log message...

		Signed-off-by: author <author@example.com>
		Reported-by: Reporter <reporter@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	git -C workdir $HELPER check-commits $POT_NO HEAD~..HEAD
'

test_expect_success "no s-o-b signature (tailing trash message)" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: has s-o-b signature

		This is body of commit log.
		more commit log message...

		Signed-off-by: author <author@example.com>
		Reported-by: Reporter <reporter@example.com>

		l10n: message should no be here
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit message body
	 ERROR commit <OID>: cannot find "Signed-off-by:" signature
	 Fix: Correct the existing sign-off and place it in the final trailer block.
	 Example: Signed-off-by: Your Name <you@example.com>
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "too long message in commit log body" '
	(
		cd workdir &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: too long commit log message body

		Start body of commit log. This is is a very long commit log message, which exceed 72
		characters.

		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit message body
	 ERROR commit <OID>: cannot find "Signed-off-by:" signature
	 ERROR commit <OID>: line #3 ("Start body ...") is too long: 84 > 72
	 Fix: Wrap the commit body at 72 characters.
	$(missing_signoff_advice)
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "merge ignores long generated subject and shortlog lines" '
	(
		cd workdir &&
		topic=topic/$(printf "%072d" 1) &&
		git checkout -b "$topic" master &&
		cat >.git/commit-message <<-\EOF &&
		l10n: topic/1

		New commit for topic/1.

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message &&

		git checkout master &&
		git -c merge.log=true merge --no-ff "$topic" &&
		git log -1 --format=%s | grep -F "$topic" &&
		git log -1 --format=%b | grep -F "$topic"
	) &&

	git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	INFO: checking commits: 2 passed.
	✅ Result: PASSED WITH WARNINGS
	EOF

	test_cmp expect actual
'

test_expect_success "merge commit subject not start with Merge and no details" '
	(
		cd workdir &&
		git checkout -b topic/2 master &&
		cat >.git/commit-message <<-\EOF &&
		l10n: topic/2

		New commit for topic/2.

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message &&

		git checkout master &&
		git -c merge.log=false merge --no-ff -m "l10n: a merge commit with a subject over fifty characters" topic/2
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit subject
	 ERROR commit <OID>: merge commit does not have prefix "Merge" in subject
	 Fix: Start with "Merge" followed by an ASCII space.
	 Example: Merge translations
	❌ Commit message body
	 ERROR commit <OID>: empty body of the commit message
	 Fix: Add a summary explaining the merge.
	 Note: Set merge.log=true to include a shortlog in future merge messages.
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	INFO: checking commits: 1 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "utf-8 characters in commit log" '
	(
		cd workdir &&

		cat >.git/commit-message <<-\EOF &&
		l10n: test: utf-8 commit message

		使用 utf-8 编码的提交说明。

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit --allow-empty -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta
	) &&

	git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	INFO: checking commits: 1 passed.
	✅ Result: PASSED WITH WARNINGS
	EOF

	test_cmp expect actual
'

test_expect_success "utf-8 characters in commit log with wrong encoding" '
	(
		cd workdir &&

		cat >.git/commit-message <<-\EOF &&
		l10n: test: utf-8 commit message

		使用 utf-8 编码的提交说明。

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git -c i18n.commitencoding=iso-8859-6 commit --allow-empty -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit log encoding
	 ERROR commit <OID>: bad iso-8859-6 characters in: "<bad encoding chars>"
	 Location: message line #3
	 Fix: Check the original bytes and save the commit text in the declared encoding.
	 git config --show-origin --get i18n.commitEncoding
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "gbk characters in commit log with proper encoding" '
	(
		cd workdir &&

		cat <<-\EOF |
		l10n: test: gbk commit message

		使用 gbk 编码的提交说明。

		Signed-off-by: Author <author@example.com>
		EOF
		iconv -f UTF-8 -t GBK >.git/commit-message &&
		test_tick &&
		git -c i18n.commitencoding=GBK commit --allow-empty -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta
	) &&

	git -C workdir $HELPER check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	INFO: checking commits: 1 passed.
	✅ Result: PASSED WITH WARNINGS
	EOF

	test_cmp expect actual
'

test_expect_success "gbk characters in commit log with wrong encoding" '
	(
		cd workdir &&

		cat <<-\EOF |
		l10n: test: gbk commit message

		使用 gbk 编码的提交说明。

		Signed-off-by: Author <author@example.com>
		EOF
		iconv -f UTF-8 -t GBK >.git/commit-message &&
		test_tick &&
		git -c i18n.commitencoding=iso-8859-6 commit --allow-empty -F .git/commit-message &&
		git cat-file commit HEAD >.git/commit-meta
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit log encoding
	 ERROR commit <OID>: bad iso-8859-6 characters in: "<bad encoding chars>"
	 Location: message line #3
	 Fix: Check the original bytes and save the commit text in the declared encoding.
	 git config --show-origin --get i18n.commitEncoding
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "bad utf-8 characters in commit log" '
	(
		cd workdir &&

		git cat-file commit HEAD >.git/commit-meta &&
		sed -e "/^encoding /d" <.git/commit-meta \
			>.git/commit-hacked-meta &&

		cid=$(git hash-object -w -t commit .git/commit-hacked-meta) &&
		git update-ref refs/heads/master $cid
	) &&

	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	stable_commit_output <out >actual &&

	cat >expect <<-EOF &&
	⚠️ Author and committer
	 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
	❌ Commit log encoding
	 ERROR commit <OID>: bad UTF-8 characters in: "<bad encoding chars>"
	 Location: message line #3
	 Fix: Check the original bytes and save the commit text in the declared encoding.
	 git config --show-origin --get i18n.commitEncoding
	INFO: checking commits: 0 passed, 1 failed.
	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "bad commit range" '
	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO -qq non_exist_commit..HEAD >out 2>&1 &&
	cat >expect <<-EOF &&
	❌ ERROR: Incomplete range coverage: missing or invalid range commit non_exist_commit
	❌ ERROR: check-commits command failed
	EOF
	test_cmp expect out
'

test_done
