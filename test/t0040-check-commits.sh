#!/bin/sh

test_description="test git-po-helper check-commits"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

# Range coverage lines are asserted in t0046. Strip them so commit-message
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
		sed -e "s/^author .*/author Jiang Xin <worldhello.net@gmail.com> $future +0000/" \
		    -e "s/^committer .*/committer Jiang Xin <worldhello.net@gmail.com> $future +0000/" \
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
		sed -e "s/^author .*/author Jiang Xin <worldhello.net@gmail.com> $future +0000/" \
		    -e "s/^committer .*/committer Jiang Xin <worldhello.net@gmail.com> $future +0000/" \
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

test_expect_success "first TEAMS file requires a valid Leader for every team" '
	git init team-workdir &&
	(
		cd team-workdir &&
		git commit --allow-empty -s -m "l10n: initial commit" &&
		mkdir po &&
		printf "Language:\tzz (New)\nMembers:\tCreator <creator@example.com>\n" >po/TEAMS &&
		printf "\nLanguage:\tyy (Invalid)\nLeader:\t\tInvalid\n" >>po/TEAMS &&
		git add po/TEAMS &&
		git commit -s -m "l10n: add teams"
	) &&
	test_expect_code 1 git -C team-workdir $HELPER check-commits $POT_NO HEAD^..HEAD >out 2>&1 &&
	test_grep "Team configuration" out &&
	test_grep ! "Changes outside po/" out &&
	test_grep ! "File access" out &&
	test_grep "po/TEAMS: new team \"zz (New)\" needs a valid Leader" out &&
	test_grep "po/TEAMS: new team \"yy (Invalid)\" needs a valid Leader" out &&
	test_grep "^  *Impact: A team without a Leader is inactive and will not receive notification emails" out &&
	test_grep "^  *Fix: Put the team creator in the Leader field" out &&
	test_grep ! "Remove the duplicate address" out
'

test_expect_success "new team cannot repeat its Leader email in Members" '
	(
		cd team-workdir &&
		git tag initial-teams &&
		printf "Language:\tzz (Renamed)\nMembers:\tCreator <creator@example.com>\n" >po/TEAMS &&
		printf "\nLanguage:\txx (Duplicate)\nLeader:\t\tLeader <owner@example.com>\n" >>po/TEAMS &&
		printf "Members:\tTranslator <other@example.com>\n\t\tAlias <OWNER AT EXAMPLE.COM>\n" >>po/TEAMS &&
		git commit -as -m "l10n: add another team"
	) &&
	test_expect_code 1 git -C team-workdir $HELPER check-commits $POT_NO HEAD^..HEAD >out 2>&1 &&
	test_grep "ERROR .*commit .*: po/TEAMS: new team \"xx (Duplicate)\" lists the Leader email \"owner@example.com\" in Members" out &&
	test_grep "^  *Fix: Remove the duplicate address from Members. Keep it in Leader" out &&
	test_grep ! "inactive and will not receive" out &&
	test_grep ! "zz (Renamed)" out
'

test_expect_success "existing inactive team and new team with distinct members pass" '
	(
		cd team-workdir &&
		git reset --hard initial-teams &&
		printf "Language:\tzz (Renamed)\nMembers:\tCreator <creator@example.com>\n" >po/TEAMS &&
		printf "\nLanguage:\txx (Active)\nLeader:\t\tLeader <owner@example.com>\n" >>po/TEAMS &&
		printf "Members:\tTranslator <other@example.com>\n" >>po/TEAMS &&
		git commit -as -m "l10n: add an active team" &&
		printf "\t\tLeader <owner@example.com>\n" >>po/TEAMS &&
		git commit -as -m "l10n: add a team member"
	) &&
	git -C team-workdir $HELPER check-commits $POT_NO initial-teams..HEAD
'

sign_fixture_head () {
	git cat-file commit HEAD >unsigned &&
	sed "/^committer /a\\
gpgsig -----BEGIN PGP SIGNATURE-----
" unsigned >signed &&
	signed_oid=$(git hash-object -t commit -w signed)
}

setup_signed_commit () {
	sign_fixture_head &&
	mkdir verify-bin &&
	REAL_GIT=$(command -v git) &&
	write_script verify-bin/git <<-EOF &&
	if test "\$1" = verify-commit
	then
		test "\$2" = --raw || exit 3
		case " \$signed_oid \$second_oid \$ssh_oid \$fixture_oids " in
		*" \$3 "*) ;;
		*) exit 3 ;;
		esac
		case "\$SIGNATURE" in
		CONFLICT) echo "[GNUPG:] VALIDSIG ABCDEF0123456789" >&2
			echo "[GNUPG:] BADSIG ABCDEF0123456789" >&2
			exit 1 ;;
		ERROR_EXIT) exit 128 ;;
		esac
		if test "\$SIGNATURE" = NO_PUBKEY
		then
			echo "[GNUPG:] ERRSIG ABCDEF0123456789 22 10 00 1797473769 9" >&2
			echo "[GNUPG:] NO_PUBKEY ABCDEF0123456789" >&2
			echo "[GNUPG:] FAILURE gpg-exit 33554433" >&2
			exit 1
		fi
		echo "[GNUPG:] \$SIGNATURE ABCDEF0123456789" >&2
		test "\$SIGNATURE" = VALIDSIG
		exit \$?
	fi
	exec "$REAL_GIT" "\$@"
	EOF
	PATH="$PWD/verify-bin:$PATH" &&
	export REAL_GIT signed_oid PATH &&
	helper="$TEST_TARGET_DIRECTORY/git-po-helper"
}

test_expect_success "signature evidence distinguishes bad signatures from missing keys" '
	(
		# GitHub Actions skips signature verification by default.
		unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
		cd team-workdir &&
		setup_signed_commit &&
		range="HEAD^..$signed_oid" &&
		for level in "" -q -qq -v
		do
			test_expect_code 0 env SIGNATURE=NO_PUBKEY "$helper" check-commits \
				$level $POT_NO "$range" >report 2>err &&
			test_must_be_empty err &&
			if test "$level" = -qq
			then
				test_grep ! "GPG signature" report &&
				test_grep ! "public key unavailable" report &&
				test_grep ! "gpg --import" report
			else
				test 1 = "$(grep -c "^⚠️ GPG signature$" report)" &&
				test 1 = "$(grep -c "WARNING .*commit .*: cannot verify signature, public key unavailable" report)" &&
				test_grep "^  *Impact: This environment" report &&
				test_grep "^  *Fix: Obtain .*trusted source" report &&
				test_grep "Verify its fingerprint" report &&
				test_grep "git verify-commit $(echo "$signed_oid" | cut -c1-7)" report
			fi || return 1
			for record in BADSIG ERRSIG
			do
				case $record in
				BADSIG) code=1 reason="invalid GPG signature" fix="origin and integrity" ;;
				ERRSIG) code=2 reason="cannot determine signature validity: exit status 1" fix="verification backend" ;;
				esac &&
				test_expect_code "$code" env SIGNATURE="$record" "$helper" check-commits \
					$level $POT_NO "$range" >out 2>err &&
				case "$record" in
				BADSIG) stream=out ;;
				ERRSIG) stream=err ;;
				esac &&
				test 1 = "$(grep -c "^❌ GPG signature$" "$stream")" &&
				test 1 = "$(grep -c "ERROR .*commit .*: .*$reason" "$stream")" &&
				test_grep "^  *Fix: .*$fix" "$stream" &&
				test_grep ! "gpg --import" "$stream" || return 1
			done
		done &&
		test_expect_code 0 env SIGNATURE=VALIDSIG "$helper" check-commits $POT_NO "$range" >report &&
		test_grep ! "GPG signature" report &&
		test_expect_code 0 env SIGNATURE=BADSIG "$helper" check-commits --no-gpg $POT_NO "$range" >report &&
		test_grep ! "GPG signature" report &&
		for record in CONFLICT ERROR_EXIT
		do
			test_expect_code 2 env SIGNATURE=$record "$helper" check-commits $POT_NO "$range" 2>err &&
			test_grep "verification backend" err &&
			test_grep ! "gpg --import" err || return 1
		done &&
		sed "s/^parent .*/parent $signed_oid/" signed >second &&
		second_oid=$(git hash-object -t commit -w second) &&
		sed "s/BEGIN PGP/BEGIN SSH/" signed >ssh &&
		ssh_oid=$(git hash-object -t commit -w ssh) &&
		export second_oid ssh_oid &&
		test_expect_code 0 env SIGNATURE=NO_PUBKEY "$helper" check-commits $POT_NO HEAD^..$second_oid >report &&
		test 2 = "$(grep -c "WARNING .*public key unavailable" report)" &&
		test 1 = "$(grep -c "^  *gpg --import" report)" &&
		test 1 = "$(grep -c "^  *Fix: Verify .*public key" report)" &&
		test_expect_code 0 env SIGNATURE=NO_PUBKEY "$helper" check-commits $POT_NO HEAD^..$ssh_oid >report &&
		test_grep "WARNING .*public key unavailable" report &&
		test_grep ! "gpg --import" report
	)
'

test_expect_success "PR 977 combines private emails, missing keys and repeated translations" '
	git clone "$PO_HELPER_TEST_REPOSITORY" pr977 &&
	(
		cd pr977 &&
		unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
		test -f po/.gitattributes || echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		GIT_AUTHOR_NAME=Alice GIT_COMMITTER_NAME=Alice &&
		GIT_AUTHOR_EMAIL=123+alice@users.noreply.github.com &&
		GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL &&
		export GIT_AUTHOR_NAME GIT_COMMITTER_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_EMAIL &&
		base=$(git rev-parse HEAD) &&
		fixture_oids= &&
		export fixture_oids &&
		for n in 4 3 6 3
		do
			cat >po/uk.po <<-EOF &&
			msgid ""
			msgstr ""
			"Project-Id-Version: Git\n"
			"Language: uk\n"
			"Content-Transfer-Encoding: 8bit\n"
			"Content-Type: text/plain; charset=UTF-8\n"

			msgid "hello"
			msgstr "hello $n"
			EOF
			git add po/uk.po &&
			printf "l10n: uk: update translation\n\n" >message &&
			case "$n" in
			4) echo "Reviewed-by: Bob <bob@example.org>" >>message ;;
			6) printf "Update translations.\nCheck spelling.\n\n" >>message ;;
			esac &&
			echo "Signed-off-by: Alice <$GIT_AUTHOR_EMAIL>" >>message &&
			git commit -F message &&
			if test -z "$fixture_oids"
			then
				setup_signed_commit
			else
				sign_fixture_head
			fi &&
			git update-ref HEAD "$signed_oid" &&
			fixture_oids="$signed_oid $fixture_oids" || return 1
		done &&
		ids=$(git rev-list "$base"..HEAD | cut -c1-7 | paste -sd " " -) &&
		for mode in "" -q -qq
		do
			test_expect_code 1 env SIGNATURE=NO_PUBKEY "$helper" check-commits $mode $POT_NO "$base"..HEAD >report &&
			test 9 = "$(grep -c "^    ERROR " report)" &&
			test 4 = "$(grep -c "^  *Fix: Amend your commit" report)" &&
			test 4 = "$(grep -c "^  *Fix: Edit the Signed-off-by trailer" report)" &&
			test 1 = "$(grep -c "git config --show-origin" report)" &&
			set -- 3 6 3 4 &&
			for id in $ids
			do
				test_grep "ERROR .*commit $id: author and committer email uses a no-reply" report &&
				test_grep "ERROR .*commit $id: line #$1: Signed-off-by uses a no-reply" report &&
				shift || return 1
			done &&
			test_grep "ERROR .*po/uk.po: 4 commits by Alice" report &&
			test_grep "^  *Commits: $ids$" report &&
			test 1 = "$(grep -c "Fix: Squash trivial" report)" &&
			if test "$mode" = -qq
			then
				test_grep ! -E "GPG signature|public key|gpg --import" report
			else
				test 4 = "$(grep -c "WARNING .*public key unavailable" report)" &&
				test 1 = "$(grep -c "^  *gpg --import" report)" &&
				test 3 = "$(grep -c "^  *Fix: Verify .*public key" report)"
			fi &&
			if test -z "$mode"
			then
				test_grep "checking commits: 0 passed, 4 failed" report
			fi || return 1
		done
	)
'

test_expect_success "unreadable TEAMS history overrides nested PO errors in either order" '
	(
		cd team-workdir &&
		git switch -c mixed-results &&
		printf "msgid \"missing translation\"\n" >po/en.po &&
		echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		git add po/en.po po/.gitattributes &&
		git commit -s -m "l10n: add incomplete PO" &&
		echo >>po/TEAMS &&
		git commit -as -m "l10n: update teams" &&
		mkdir history-bin &&
		REAL_GIT=$(command -v git) &&
		write_script history-bin/git <<-EOF &&
		if test -n "\$MISSING"
		then
			if test "\$1" = show && test "\$2" = "\$MISSING:po/TEAMS"
			then
				exit 1
			fi
			teams=\$("$REAL_GIT" rev-parse "\$MISSING:po/TEAMS" 2>/dev/null) &&
			if test "\$1" = cat-file && test "\$2" = blob && test "\$3" = "\$teams"
			then
				exit 1
			fi
		fi
		exec "$REAL_GIT" "\$@"
		EOF
		PATH="$PWD/history-bin:$PATH" &&
		export REAL_GIT PATH &&
		helper="$TEST_TARGET_DIRECTORY/git-po-helper" &&
		for parent in HEAD^ HEAD~3
		do
			test_expect_code 2 env MISSING=$(git rev-parse "$parent") "$helper" check-commits \
				--no-check-filter $POT_NO HEAD~3..HEAD >out 2>&1 &&
			test_grep "cannot read previous team registry" out &&
			test_grep ! "Changes outside po/" out &&
			test_grep "Syntax check with msgfmt" out || return 1
		done &&
		test_expect_code 2 env MISSING=$(git rev-parse HEAD) "$helper" check-commits $POT_NO HEAD^..HEAD >out 2>&1 &&
		test_grep "File access" out &&
		test_grep "fail to checkout po/TEAMS" out &&
		test_grep ! "Team configuration" out &&
		test_grep ! "Changes outside po/" out &&
		test_expect_code 1 "$helper" check-commits --no-check-filter $POT_NO HEAD~3..HEAD &&
		test_expect_code 0 "$helper" check-commits $POT_NO HEAD^..HEAD &&
		test_expect_code 0 "$helper" check-commits $POT_NO HEAD..HEAD &&
		test_expect_code 2 "$helper" check-commits $POT_NO invalid-revision &&

		echo "Unknown: field" >>po/TEAMS &&
		echo outside >outside &&
		git add outside po/TEAMS &&
		git commit -s -m "l10n: mix team and path errors" &&
		for mode in "" -q -qq -v
		do
			test_expect_code 2 env MISSING=$(git rev-parse HEAD^) "$helper" $mode check-commits \
				$POT_NO HEAD^..HEAD >stdout 2>err &&
			test_grep ! "cannot read previous team registry" stdout &&
			test_grep "cannot read previous team registry" err &&
			test_grep "Incomplete range coverage" err &&
			test_grep ! "found changes beyond" stdout &&
			test_grep ! "Impact: Checking stopped" stdout &&
			test_grep ! "Team configuration" stdout &&
			test_grep ! "File access" stdout &&
			test_grep ! "bad syntax at po/TEAMS" stdout &&
			test_grep ! "needs a valid Leader" stdout &&
			case "$mode" in
			-qq) test_grep ! "tree.review-required" stdout &&
				test_grep ! "checking commits:" stdout ;;
			-q) test_grep "tree.path-denied .*outside" stdout &&
				test_grep ! "checking commits:" stdout ;;
			*) test_grep "tree.path-denied .*outside" stdout &&
				test_grep "checking commits: 0 passed, 1 failed" stdout ;;
			esac || return 1
		done
	)
'

test_expect_success "root commit with TEAMS requires a Leader" '
	git init root-team-workdir &&
	(
		cd root-team-workdir &&
		mkdir po &&
		printf "Language:\tzz (Root Team)\n" >po/TEAMS &&
		git add po/TEAMS &&
		git commit -s -m "l10n: add teams in root commit"
	) &&
	test_must_fail git -C root-team-workdir $HELPER check-commits $POT_NO HEAD >out 2>&1 &&
	test_grep "po/TEAMS: new team \"zz (Root Team)\" needs a valid Leader" out
'

test_expect_success "merge checks new teams against its first parent" '
	(
		cd team-workdir &&
		git switch -c incoming-team initial-teams &&
		printf "Language:\tzz (Existing)\n\nLanguage:\tww (Merged Team)\n" >po/TEAMS &&
		git commit -as -m "l10n: add incoming team" &&
		git switch -c team-merge-base initial-teams &&
		git merge --no-ff --signoff -m "l10n: merge incoming team" incoming-team
	) &&
	test_must_fail git -C team-workdir $HELPER check-commits $POT_NO HEAD ^HEAD^1 ^HEAD^2 >out 2>&1 &&
	test_grep "po/TEAMS: new team \"ww (Merged Team)\" needs a valid Leader" out &&
	test_grep ! "zz (Existing)" out
'

test_expect_success "identity email errors survive quiet modes and do not hide other findings" '
	(
		cd workdir &&
		sign="Signed-off-by: Alice <alice@example.com>" &&
		export GIT_AUTHOR_NAME GIT_COMMITTER_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_EMAIL &&
		GIT_AUTHOR_NAME=Alice GIT_COMMITTER_NAME=Alice &&
		GIT_AUTHOR_EMAIL=123+alice@users.noreply.github.com &&
		GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL git commit --allow-empty -m "missing prefix" -m "$sign" &&
		GIT_COMMITTER_NAME=GitHub GIT_COMMITTER_EMAIL=noreply@github.com &&
		git commit --allow-empty -m "l10n: hosted edit" -m "$sign" &&
		for mode in "" -q -qq
		do
			test_expect_code 1 git $HELPER check-commits $mode $POT_NO HEAD~2..HEAD >report 2>err &&
			test_grep "author and committer email .*no-reply" report &&
			test_grep "author uses a no-reply" report &&
			test_grep "committer uses a no-reply" report &&
			test_grep "does not have prefix" report &&
			test_grep "Possible cause: .*Keep my email addresses private" report &&
			test_grep ! "Contact email" report &&
			test 2 = "$(grep -c "^  *Fix: Amend your commit" report)" &&
			test 1 = "$(grep -c "git config --show-origin" report)" || return 1
		done &&
		GIT_AUTHOR_NAME=GitHub GIT_AUTHOR_EMAIL=noreply@github.com &&
		git commit --allow-empty -m "l10n: shared platform identity" -m "$sign" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report 2>err &&
		test_grep "author and committer email .*no-reply" report &&
		test_grep "GitHub may have committed" report &&
		test_grep ! "reset-author" report &&
		GIT_AUTHOR_EMAIL=alice@example.com GIT_AUTHOR_NAME=NoReply &&
		git commit --allow-empty -m "l10n: preserve author" -m "$sign" &&
		for mode in "" -q -qq
		do
			test_expect_code 1 git $HELPER check-commits $mode $POT_NO HEAD^..HEAD >report 2>err &&
			test_grep "❌ Author and committer" report &&
			test_grep "ERROR .*committer uses a no-reply" report &&
			test_grep ! "Contact email" report &&
			test_grep "GitHub may have committed" report &&
			test_grep ! "reset-author" report || return 1
		done &&
		GIT_COMMITTER_EMAIL=bob@example.com &&
		GIT_AUTHOR_EMAIL=alice@users.noreply.github.com git commit --allow-empty -m "l10n: private author" -m "$sign" &&
		for mode in "" -q -qq
		do
			test_expect_code 1 git $HELPER check-commits $mode $POT_NO HEAD^..HEAD >report 2>err &&
			test_grep "❌ Author and committer" report &&
			test_grep "ERROR .*author uses a no-reply" report &&
			test_grep ! "Contact email" report &&
			test_grep "git config --show-origin" report || return 1
		done &&
		for email in "" alice@localhost
		do
			GIT_AUTHOR_EMAIL=$email git commit --allow-empty -m "l10n: malformed contact" -m "$sign" &&
			test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report 2>err &&
			test_grep "bad format for author field" report &&
			test_grep ! "author has .*email address" report &&
			test_grep "^  *Fix: Amend your commit" report &&
			test_grep ! "Contact email" report || return 1
		done &&
		git commit --allow-empty -m "l10n: local commit" -m "$sign" &&
		git $HELPER check-commits $POT_NO HEAD^..HEAD >report 2>err &&
		test_grep "are different" report &&
		test_grep ! "Contact email" report
	)
'

check_trailers () {
	code=$1 &&
	shift &&
	printf "%s\n" "l10n: trailers" "" "$@" >message &&
	git commit --allow-empty -F message &&
	test_expect_code "$code" git $HELPER check-commits $mode $POT_NO HEAD^..HEAD >report 2>err
}

test_expect_success "each trailer is checked independently of the required sign-off" '
	(
		cd workdir &&
		ok="Signed-off-by: Alice <alice@example.com>" &&
		bad="Signed-off-by: Bob <noreply@example.com> (translator)" &&
		review="Reviewed-by: Bob <noreply@example.com>" &&
		private="Co-authored-by: A <a@users.noreply.github.com>" &&
		for mode in "" -q -qq
		do
			check_trailers 1 "$ok (translator)" &&
			test_grep "line #3: Signed-off-by has extra text" report &&
			check_trailers 1 "Signed-off-by: <alice@example.com>" &&
			test_grep "line #3: Signed-off-by has no signer name" report &&
			check_trailers 1 "$ok" "$bad" &&
			test_grep "❌ Commit message body" report &&
			test_grep "ERROR .*line #4: Signed-off-by uses .*<noreply@example.com>" report &&
			test_grep "^  *Fix: Edit the Signed-off-by trailer" report &&
			check_trailers 1 "$bad" "$review" "$private" &&
			test_grep "ERROR .*line #3: Signed-off-by uses" report &&
			test_grep "^  *Fix: Edit the Signed-off-by trailer" report &&
			if test "$mode" = -qq
			then
				test_grep ! -E "Reviewed-by|Keep my email|⚠️ Commit message body" report
			else
				test_grep "WARNING .*line #4: Reviewed-by uses" report &&
				test_grep "Keep my email" report
			fi &&
			check_trailers 0 "$ok" "$review" &&
			test_grep ! ERROR report &&
			if test "$mode" = -qq
			then
				test_grep ! -E "Commit message body|Reviewed-by|Contact email|Changing user.email" report
			else
				test_grep "⚠️ Commit message body" report &&
				test_grep "WARNING .*line #4: Reviewed-by uses" report &&
				test_grep "^  *Fix: Edit the Reviewed-by trailer" report
			fi &&
			check_trailers 1 "$ok" "Reviewed-by:" &&
			test_grep "ERROR .*no colon in signature at line #4" report &&
			test_grep "^  *Fix: Format the trailer as Key: value" report &&
			if test "$mode" = -qq
			then
				test_grep ! "has no email" report
			else
				test_grep "WARNING .*line #4: Reviewed-by has no email" report
			fi || return 1
		done &&
		mode= &&
		check_trailers 1 "$bad" "Signed-off-by: A <>" &&
		test_grep "ERROR .*line #3: Signed-off-by uses" report &&
		test_grep "ERROR .*line #4: Signed-off-by has no email" report &&
		test_grep "0 passed, 1 failed" report &&
		check_trailers 0 "$ok" "Reviewed-by: A" "Reviewed-by: A <>" "$private" "Custom-by: X <invalid>" "ReViEwEd-By: A <noreply@example.com>" &&
		test 5 = "$(grep -c "WARNING .*line #" report)" &&
		test_grep "WARNING .*line #7: Custom-by has an invalid" report &&
		test_grep "WARNING .*line #8: ReViEwEd-By uses" report &&
		test_grep "1 passed\." report &&
		check_trailers 1 "$bad" "$ok" &&
		test_grep "ERROR .*line #3: Signed-off-by uses" report &&
		git cat-file commit HEAD | sed "/^committer /a\\
encoding bogus
" >invalid &&
		oid=$(git hash-object -t commit -w invalid) &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..$oid >report 2>err &&
		test_grep "unsupported encoding" report && test_grep "Signed-off-by uses" report &&
		for prefix in "" "$ok"
		do
			check_trailers 1 ${prefix:+"$prefix"} "signed-off-by: B <noreply@example.com>" &&
			test_grep "ERROR .*signed-off-by uses" report &&
			if test -z "$prefix"
			then
				test_grep "cannot find" report
			else
				test_grep ! "cannot find" report
			fi || return 1
		done &&
		check_trailers 1 "signed-off-by: A <a@example.com>" "$review" &&
		test_grep "cannot find" report && test_grep "WARNING .*Reviewed-by uses" report &&
		GIT_AUTHOR_EMAIL=noreply@example.com check_trailers 1 "$bad" "$review" &&
		test_grep "author uses" report && test_grep "Signed-off-by uses" report && test_grep "Reviewed-by uses" report &&
		check_trailers 0 "$review" "" "$ok" "signed-off-by: A <a@example.com>" "Cc: B <noreply@example.com>" &&
		test_grep ! "Contact email" report
	)
'

translation_commit () {
	printf "\n" >>"po/$3.po" &&
	git add "po/$3.po" &&
	GIT_AUTHOR_NAME=$1 GIT_AUTHOR_EMAIL=$1@example.com \
	GIT_COMMITTER_NAME=$2 GIT_COMMITTER_EMAIL=$2@example.com \
	git commit -s -m "l10n: update $3"
}

test_expect_success "group translations by original author and path in traversal order" '
	git clone "$PO_HELPER_TEST_REPOSITORY" groups &&
	(
		cd groups &&
		test -f po/.gitattributes || echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		base=$(git rev-parse HEAD) &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: zh_CN\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "hello"
		msgstr "hello"
		EOF
		translation_commit Alice Alice zh_CN &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		translation_commit Alice Alice zh_CN &&
		ids=$(git rev-list "$base"..HEAD | cut -c1-7 | paste -sd " " -) &&
		for mode in "" -q -qq
		do
			git $HELPER check-commits $POT_NO $mode "$base"..HEAD >report &&
			case "$mode" in
			-qq) test_grep ! -E "Multiple translation|commits by|$ids|Squash trivial|git rebase|po/README" report ;;
			*) test_grep "Multiple translation commits" report &&
				test_grep "WARNING .*po/zh_CN.po: 2 commits by Alice <Alice@example.com>" report &&
				test_grep "^  *Commits: $ids$" report &&
				test_grep "^  *Reason:$" report &&
				test_grep "^  *- Atomic code commits" report &&
				test_grep "^  *simplify review and support git bisect" report &&
				test_grep "^  *- Translation updates rarely need" report &&
				test_grep "^  *Later commits often correct mistakes" report &&
				test_grep "^  *- Keeping these intermediate changes" report &&
				test_grep "^  *history and redundant objects" report &&
				test_grep "^  *- Git.*localization guidelines in po/README.md" report &&
				test_grep "^  *recommend squashing trivial l10n commits" report &&
				test_grep "^  *Fix: Squash trivial commits" report &&
				test_grep "^  *1\. Run git rebase -i <base>" report &&
				test_grep "^  *Note: Keep other authors" report &&
				test_grep "^  *See: .*po/README.md" report ;;
			esac || return 1
		done &&
			test_expect_code 2 env MAX_COMMITS=1 git $HELPER check-commits $POT_NO "$base"..HEAD >report 2>err &&
			test_grep "exceed MAX_COMMITS=1" err &&
			test_grep ! "Multiple translation" report &&
		base=$(git rev-parse HEAD) &&
		translation_commit Alice Bob zh_CN &&
		translation_commit Igor Bob zh_CN &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		translation_commit Alice Bob zh_CN &&
		translation_commit Igor Bob zh_CN &&
		translation_commit Igor Bob zh_CN &&
		test_expect_code 1 git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep "WARNING .*2 commits by Alice" report &&
		test_grep "ERROR .*3 commits by Igor" report &&
		test 1 = "$(grep -c "Fix: Squash trivial" report)" &&
		base=$(git rev-parse HEAD) &&
		sed "s/Language: zh_CN/Language: fr/" po/zh_CN.po >po/fr.po &&
		translation_commit Alice Bob zh_CN &&
		translation_commit Alice Bob fr &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		translation_commit Alice Alice fr &&
		translation_commit Alice Alice zh_CN &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		grep "WARNING .*commits by" report >paths &&
		test "$(sed -n "1p" paths)" = "    WARNING  po/fr.po: 2 commits by Alice <Alice@example.com>" &&
		test "$(sed -n "2p" paths)" = "    WARNING  po/zh_CN.po: 2 commits by Alice <Alice@example.com>" &&
		test 2 = "$(grep -c "^  *Commits: " report)" &&
		test 1 = "$(grep -c "^  *Reason:$" report)" &&
		test 1 = "$(grep -c "^  *Fix: Squash trivial commits" report)" &&
		echo outside >other &&
		git add other &&
		git commit -s -m "l10n: outside" &&
		translation_commit Alice Alice zh_CN &&
		test_expect_code 1 env GITHUB_ACTIONS=true GITHUB_EVENT_NAME=push git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep "tree.path-denied .*other" report &&
		test_grep ! "Checking stopped" report &&
		test_grep "ERROR .*3 commits by Alice" report
	)
'

check_alice_group () {
	level=WARNING &&
	if test "$1" -ge 3
	then
		level=ERROR
	fi &&
	test 1 = "$(grep -c "$level .*commits by" report)" &&
	test_grep "$level .*po/zh_CN.po: $1 commits by Alice <Alice@example.com>$" report &&
	test_grep "^  *Commits: $2$" report &&
	test 1 = "$(grep -c "Squash trivial commits" report)"
}

test_expect_success "commit-window requires a positive duration in days or months" '
	for bad in "" 0d 1 2w -1m 999999999999999m
	do
		test_expect_code 2 git -C groups $HELPER check-commits --commit-window="$bad" HEAD..HEAD 2>err &&
		test_grep "invalid --commit-window" err || return 1
	done
'

test_expect_success "rolling windows use author dates and merge reports without adding peaks" '
	git clone groups windows &&
	(
		cd windows &&
		test -f po/.gitattributes || echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		echo "Alice <Alice@example.com> <Alias@example.com>" >.mailmap &&
		base=$(git rev-parse HEAD) &&
		export GIT_AUTHOR_DATE &&
		GIT_AUTHOR_DATE="2001-01-01 00:00:00 +0000" &&
		translation_commit Alice Alice zh_CN &&
		GIT_AUTHOR_DATE="2001-01-31 00:00:00 +0000" &&
		translation_commit Alice Alice zh_CN &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		GIT_AUTHOR_DATE="2001-01-16 00:00:00 +0000" &&
		translation_commit Alias Alice zh_CN &&
		ids=$(git rev-list "$base"..HEAD | cut -c1-7 | paste -sd " " -) &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test 1 = "$(grep -c "WARNING .*3 commits by Alice" report)" &&
		test_grep "Peak: 2 commits in 30d" report &&
		test_grep "^  *Commits: $ids$" report &&
		git $HELPER check-commits --no-use-mailmap $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		for duration in 60d 2m
		do
			test_expect_code 1 git $HELPER check-commits --commit-window="$duration" $POT_NO "$base"..HEAD >report &&
			check_alice_group 3 "$ids" &&
			test_grep "Peak: 3 commits in 60d" report &&
			test_grep "Translation window violations: 1" report || return 1
		done &&
		git $HELPER check-commits --commit-window=2m $POT_NO HEAD^..HEAD >report &&
		test_grep ! "Multiple translation" report
	)
'

test_expect_success "root PO additions, edits and deletions count without reading deleted files" '
	git init root-window &&
	(
		cd root-window &&
		mkdir po &&
		cp ../groups/po/zh_CN.po po/zh_CN.po &&
		echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		git add po/.gitattributes &&
		translation_commit Alice Alice zh_CN &&
		translation_commit Alice Alice zh_CN &&
		git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep "WARNING .*2 commits by Alice" report &&
		git rm po/zh_CN.po &&
		GIT_AUTHOR_NAME=Alice GIT_AUTHOR_EMAIL=Alice@example.com git commit -s -m "l10n: delete" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep "ERROR .*3 commits by Alice" report &&
		test_grep ! "fail to checkout" report &&
		mkdir -p po &&
		cp ../groups/po/zh_CN.po po/zh_CN.po &&
		translation_commit Alice Alice zh_CN &&
		git mv po/zh_CN.po po/fr.po &&
		sed "s/Language: zh_CN/Language: fr/" po/fr.po >fixed &&
		mv fixed po/fr.po &&
		git add po/fr.po &&
		GIT_AUTHOR_NAME=Alice GIT_AUTHOR_EMAIL=Alice@example.com git commit -s -m "l10n: rename" &&
		translation_commit Alice Alice fr &&
		git $HELPER check-commits $POT_NO HEAD~3..HEAD >report &&
		test_grep "WARNING .*po/zh_CN.po: 2 commits by Alice" report &&
		test_grep "WARNING .*po/fr.po: 2 commits by Alice" report
	)
'

test_expect_success "mailmap unifies translation authors and equivalent committers only" '
	(
		cd groups &&
		base=$(git rev-parse HEAD) &&
		translation_commit Old Alias zh_CN &&
		translation_commit Alice Alice zh_CN &&
		ids=$(git rev-list "$base"..HEAD | cut -c1-7 | paste -sd " " -) &&
		cat >aliases <<-EOF &&
		Alice <Alice@example.com> Old <Old@example.com>
		Alice <Alice@example.com> <Alias@example.com>
		Alice <Alice@example.com> <noreply@example.com>
		EOF
		git -c log.mailmap=false -c mailmap.file=aliases $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		check_alice_group 2 "$ids" &&
		test_grep ! "author and committer are different" report &&
		cp aliases .mailmap &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		check_alice_group 2 "$ids" &&
		test_grep ! "author and committer are different" report &&
		git $HELPER check-commits --no-use-mailmap $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		test_grep "author and committer are different" report &&
		translation_commit Old Bob zh_CN &&
		git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "Author: Old <Old@example.com>" report &&
		test_grep "Committer: Bob <Bob@example.com>" report &&
		translation_commit noreply Alice zh_CN &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "author uses a no-reply address <noreply@example.com>" report &&
		test_grep ! "author and committer are different" report &&
		rm .mailmap aliases
	)
'

test_expect_success "check-commits uses mailmap.blob without a worktree mailmap" '
	git clone groups blob-map &&
	(
		cd blob-map &&
		translation_commit Old Alice zh_CN &&
		translation_commit Alice Alice zh_CN &&
		ids=$(git rev-list HEAD~2..HEAD | cut -c1-7 | paste -sd " " -) &&
		echo "Alice <Alice@example.com> <Old@example.com>" >aliases &&
		blob=$(git hash-object -w aliases) &&
		test_path_is_missing .mailmap &&
		git -c mailmap.blob="$blob" $HELPER check-commits --no-check-filter $POT_NO HEAD~2..HEAD >report &&
		check_alice_group 2 "$ids" &&
		test_grep ! "author and committer are different" report
	)
'

test_expect_success "bare check-commits uses HEAD:.mailmap for an earlier range" '
	mv blob-map/aliases blob-map/.mailmap &&
	git -C blob-map add .mailmap &&
	git -C blob-map commit -m "add mailmap" &&
	git clone --bare blob-map blob-map.git &&
	(
		cd blob-map.git &&
		ids=$(git rev-list HEAD~3..HEAD^ | cut -c1-7 | paste -sd " " -) &&
		git $HELPER check-commits --no-check-filter $POT_NO HEAD~3..HEAD^ >report &&
		check_alice_group 2 "$ids" &&
		test_grep ! "author and committer are different" report &&
		git $HELPER check-commits --no-use-mailmap --no-check-filter $POT_NO HEAD~3..HEAD^ >report &&
		test_grep ! "Multiple translation" report &&
		test_grep "author and committer are different" report
	)
'

test_expect_success "transcode author and committer names before mapping a range" '
	git clone groups encoded &&
	(
		cd encoded &&
		test -f po/.gitattributes || echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		base=$(git rev-parse HEAD) &&
		cat >.mailmap <<-EOF &&
		Alice <Alice@example.com> José <old@example.com>
		Alice <Alice@example.com> 小明 <old@example.com>
		EOF
		latin=$(printf "José" | iconv -f UTF-8 -t ISO-8859-1) &&
		gbk=$(printf "小明" | iconv -f UTF-8 -t GBK) &&
		printf "\n" >>po/zh_CN.po &&
		GIT_AUTHOR_NAME="$latin" GIT_AUTHOR_EMAIL=old@example.com \
		GIT_COMMITTER_NAME=Alice GIT_COMMITTER_EMAIL=Alice@example.com \
			git -c i18n.commitEncoding=ISO-8859-1 commit -a -s -m "l10n: first" &&
		printf "\n" >>po/zh_CN.po &&
		GIT_AUTHOR_NAME=Alice GIT_AUTHOR_EMAIL=Alice@example.com \
		GIT_COMMITTER_NAME="$gbk" GIT_COMMITTER_EMAIL=old@example.com \
			git -c i18n.commitEncoding=GBK commit -a -s -m "l10n: second" &&
		ids=$(git rev-list "$base"..HEAD | cut -c1-7 | paste -sd " " -) &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		check_alice_group 2 "$ids" &&
		test_grep ! "author and committer are different" report &&
		git $HELPER check-commits --no-use-mailmap $POT_NO "$base"..HEAD >raw &&
		test 2 = "$(grep -c "author and committer are different" raw)" &&
		test_grep ! "Multiple translation" raw &&
		git -c mailmap.blob=HEAD $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test 1 = "$(grep -c "mailmap is not a blob" report)" &&
		check_alice_group 2 "$ids"
	)
'

test_expect_success "mailmap comparison follows git log even with a malformed GBK body" '
	(
		cd encoded &&
		git cat-file commit HEAD >bad-body &&
		printf "\377\n" >>bad-body &&
		bad=$(git hash-object -w -t commit bad-body) &&
		ids=$(git rev-list HEAD~2.."$bad" | cut -c1-7 | paste -sd " " -) &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD~2.."$bad" >report &&
		test_grep "bad GBK characters" report &&
		git log -1 --encoding=UTF-8 --format="%aN <%aE>" "$bad" >author &&
		git log -1 --encoding=UTF-8 --format="%cN <%cE>" "$bad" >committer &&
		if cmp -s author committer
		then
			test_grep ! "author and committer are different" report
		else
			test_grep "author and committer are different" report
		fi &&
		check_alice_group 2 "$ids"
	)
'

test_expect_success "check-commits keeps Git trace separate from mailmap diagnostics" '
	(
		cd encoded &&
		GIT_TRACE=1 git $HELPER check-commits $POT_NO HEAD~2..HEAD >report 2>err &&
		test_grep "trace: .*log --no-walk" err &&
		test_grep ! "WARNING: git log" report &&
		GIT_TRACE=1 git -c mailmap.blob=HEAD $HELPER check-commits $POT_NO HEAD~2..HEAD >report 2>err &&
		test_grep "WARNING: git log: error: mailmap is not a blob" report &&
		test_grep ! "WARNING: .*trace:" report
	)
'

test_expect_success "partial mailmap output restores raw comparisons and groups for the entire range" '
	(
		cd encoded &&
		mkdir bin &&
		REAL_GIT=$(command -v git) &&
		write_script bin/git <<-EOF &&
		if test "\$1" = log
		then
			read -r oid &&
			cat >/dev/null &&
			printf "%s\000Alice <Alice@example.com>\000Alice <Alice@example.com>\n" "\$oid"
			exit 0
		fi
		exec "$REAL_GIT" "\$@"
		EOF
		PATH="$PWD/bin:$PATH" &&
		export REAL_GIT PATH &&
		git-po-helper --no-special-gettext-versions check-commits $POT_NO HEAD~2..HEAD >report &&
		test 1 = "$(grep -c "using original identities for the entire range" report)" &&
		test 2 = "$(grep -c "author and committer are different" report)" &&
		test_grep ! "Multiple translation" report
	)
'

test_expect_success "interleaved authors stay separate across changes of committer" '
	(
		cd groups &&
		MAX_COMMITS=10 &&
		export MAX_COMMITS &&
		base=$(git rev-parse HEAD) &&
		translation_commit Alice Alice zh_CN &&
		translation_commit Igor Bob zh_CN &&
		git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
		test_grep ! "Multiple translation" report &&
		for who in Bob Alice Bob Alice GitHub
		do
			translation_commit Alice "$who" zh_CN || return 1
		done &&
		for who in normal noreply
		do
			if test "$who" = noreply
			then
				GIT_COMMITTER_NAME=GitHub GIT_COMMITTER_EMAIL=noreply@github.com \
					git commit --amend --no-edit
			fi &&
			ids=$(git rev-list --author=Alice "$base"..HEAD | cut -c1-7 | paste -sd " " -) &&
			test_expect_code 1 git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
			check_alice_group 6 "$ids" &&
			grep -E "^    (WARNING|ERROR) " report >first &&
			test_expect_code 1 git $HELPER check-commits $POT_NO "$base"..HEAD >report &&
			grep -E "^    (WARNING|ERROR) " report >second &&
			test_cmp first second || return 1
		done &&
		test_grep "ERROR .*committer uses a no-reply address <noreply@github.com>" report &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep ! "Multiple translation" report
	)
'

test_expect_success "email failures preserve later checks, grouping and signature status" '
	(
		cd groups &&
		unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
		MAX_COMMITS=10 GIT_AUTHOR_NAME=Alice GIT_AUTHOR_EMAIL=Alice@example.com &&
		GIT_COMMITTER_NAME=Alice GIT_COMMITTER_EMAIL=Alice@example.com &&
		export MAX_COMMITS GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL &&
		base=$(git rev-parse HEAD) &&
		translation_commit Alice Alice zh_CN &&
		c=$(git rev-parse HEAD | cut -c1-7) &&
		printf "\n" >>po/zh_CN.po &&
		git commit -a -m "l10n: update B" -m "Signed-off-by: Alice <>" &&
		b=$(git rev-parse HEAD | cut -c1-7) &&
		printf "\n" >>po/zh_CN.po &&
		GIT_COMMITTER_EMAIL=noreply@example.com git commit -a -m "update A" \
			-m "Signed-off-by: Alice <no-reply@example.org>" &&
		setup_signed_commit &&
		a=$(echo "$signed_oid" | cut -c1-7) &&
		for record in BADSIG ERRSIG VALIDSIG
		do
			case $record in
			BADSIG) code=1 reason="invalid GPG signature" ;;
			ERRSIG) code=2 reason="cannot determine signature validity: exit status 1" ;;
			VALIDSIG) code=1 reason= ;;
			esac &&
			test_expect_code "$code" env SIGNATURE="$record" "$helper" check-commits \
				$POT_NO "$base..$signed_oid" >report 2>err &&
			test_grep "ERROR .*commit $a: committer uses a no-reply address <noreply@example.com>" report &&
			test_grep "ERROR .*commit $a: subject .*does not have prefix \"l10n:\"" report &&
			test_grep "ERROR .*commit $a: line #3: Signed-off-by uses a no-reply address <no-reply@example.org>" report &&
			test_grep "ERROR .*commit $b: line #3: Signed-off-by has no email address" report &&
			if test "$record" = ERRSIG
			then
				test_grep "ERROR .*commit $a: .*$reason" err &&
				test_grep ! "GPG signature" report
			elif test -n "$reason"
			then
				test_grep "ERROR .*commit $a: .*$reason" report
			else
				test_grep ! "GPG signature" report
			fi &&
			check_alice_group 3 "$a $b $c" &&
			test 1 = "$(grep -c "git config --show-origin" report)" &&
			test 1 = "$(grep -c "checking commits:" report)" &&
			test_grep "checking commits: 1 passed, 2 failed" report || return 1
		done
	)
'

test_expect_success "trailer advice stays with each finding across a commit range" '
	(
		cd groups &&
		base=$(git rev-parse HEAD) &&
		git commit --allow-empty -m "bad subject" -m "Signed-off-by: Alice <>" &&
		git commit --allow-empty -m "l10n: review" -m "Signed-off-by: Alice <alice@example.org>
Reviewed-by: Bob <noreply@example.org>" &&
		id=$(git rev-parse HEAD | cut -c1-7) &&
		for mode in "" -q -qq
		do
			test_expect_code 1 git $HELPER check-commits $mode $POT_NO "$base"..HEAD >report &&
			test_grep ! "Contact email" report &&
			test 1 = "$(grep -c "Changing user.email" report)" &&
			grep -A1 "line #3: Signed-off-by has no email" report >signoff &&
			test_grep "^  *Fix: Edit the Signed-off-by trailer" signoff &&
			if test "$mode" = -qq
			then
				test_grep ! "Reviewed-by" report
			else
				grep -A1 "commit $id: line #4: Reviewed-by uses a no-reply address" report >review &&
				test_grep "^  *Fix: Edit the Reviewed-by trailer" review
			fi || return 1
		done
	)
'

workflow=.github/workflows/l10n.yml

test_expect_success "workflow-only root and ordinary commits accept ci or l10n" '
	git init workflows &&
	(
		cd workflows &&
		mkdir -p .github/workflows &&
		echo root >"$workflow" &&
		git add "$workflow" &&
		git commit -s -m "ci: add workflow" &&
		git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep ! -E "Changes outside po/|Commit subject|msgfmt|break because" report &&
		echo unrelated >outside &&
		git add outside &&
		git commit --amend --no-edit &&
		test_expect_code 1 env GITHUB_ACTIONS=false GITHUB_EVENT_NAME= git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep "does not have prefix" report &&
		test_grep "Changes outside po/" report &&
		git rm "$workflow" &&
		git commit -s -m "ci: drop workflow" &&
		mkdir -p .github/workflows &&
		echo added >"$workflow" &&
		git add "$workflow" &&
		git commit -s -m "ci: report passing l10n checks in PR comments" &&
		echo modified >>"$workflow" &&
		git commit -as -m "l10n: adjust workflow" &&
		git $HELPER check-commits $POT_NO HEAD~3..HEAD >report &&
		test_grep "3 passed" report &&
		test_grep "tree.review-required .*l10n.yml" report &&
		test_grep ! -E "Changes outside po/|Commit subject|msgfmt|break because" report &&
		for mode in "" -q -qq
		do
			git commit --amend -s -m "fix: wrong prefix" &&
			test_expect_code 1 git $HELPER check-commits $mode $POT_NO HEAD^..HEAD >report &&
			test_grep "ERROR .*commit .*fix: wrong.*ci:.*l10n:.*space" report &&
			test_grep "Example: ci: adjust checks" report || return 1
		done &&
		git commit --amend -m "ci: no sign-off." &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "no s-o-b" report &&
		test_grep "end with period" report &&
		test_grep ! "prefix" report
	)
'

test_expect_success "workflow prefix is local to each commit and excludes mixed changes" '
	(
		cd workflows &&
		git commit --amend -s -m "ci: first" &&
		mkdir po &&
		test -f po/.gitattributes || echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: zh_CN\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "hello"
		msgstr "hello"
		EOF
		git add po &&
		git commit -s -m "ci: translation" &&
		echo last >>"$workflow" &&
		git commit -as -m "ci: last" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD~3..HEAD >report &&
		test_grep "2 passed, 1 failed" report &&
		test_grep "commit $(git rev-parse HEAD^ | cut -c1-7): subject .*does not have prefix" report &&
		git reset --soft HEAD^ &&
		git restore --staged "$workflow" &&
		git commit --amend -s -m "l10n: translation" &&
		git commit -as -m "ci: last" &&
		git $HELPER check-commits $POT_NO HEAD~3..HEAD &&
		for file in po/README.md po/zh_CN.po
		do
			echo >>"$file" &&
			echo next >>"$workflow" &&
			git add "$workflow" "$file" &&
			git commit -s -m "ci: mixed" &&
			test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
			test_grep "does not have prefix" report &&
			test_grep ! "Example: ci:" report &&
			git commit --amend -s -m "l10n: mixed" &&
			git $HELPER check-commits $POT_NO HEAD^..HEAD >report || return 1
		done &&
		test_grep "Syntax check with msgfmt" report
	)
'

test_expect_success "empty, merged and renamed workflow changes retain existing checks" '
	(
		cd workflows &&
		git commit --allow-empty -s -m "ci: empty" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "does not have prefix" report &&
		git switch -c topic &&
		echo topic >>"$workflow" &&
		git commit -as -m "ci: topic" &&
		git switch - &&
		git merge --no-ff -m "ci: merge" -m "Merge details" topic &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD ^HEAD^1 ^HEAD^2 >report &&
		test_grep "merge commit does not have prefix" report &&
		git mv "$workflow" .github/workflows/l10n.yaml &&
		git commit -s -m "ci: rename" &&
		test_expect_code 1 env -u GITHUB_ACTIONS -u GITHUB_EVENT_NAME git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "does not have prefix" report &&
			test_grep "tree.path-denied .*l10n.yaml" report &&
			test_grep "tree.review-required .*l10n.yml" report &&
		for event in push pull_request pull_request_target
		do
			test_expect_code 1 env GITHUB_ACTIONS=true GITHUB_EVENT_NAME=$event git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
			test_grep "tree.path-denied .*l10n.yaml" report &&
			test_grep "does not have prefix" report &&
			test_grep ! "Checking stopped" report &&
			test_grep ! "found changes beyond" report || return 1
		done
	)
'

test_expect_success "group outside paths safely without stopping a mixed commit" '
	(
		cd workflows &&
		odd=$(printf "line\nERROR fake\t\033") &&
		tab=$(printf "a\tb") &&
		literal="a\tb" &&
		quoted=$(printf "it\047s") &&
		touch "$quoted" "\$(example)" "$odd" "$tab" "$literal" &&
		echo >>po/zh_CN.po &&
		git --literal-pathspecs add "$quoted" "\$(example)" "$odd" "$tab" "$literal" po/zh_CN.po &&
		git commit -s -m "l10n: mixed paths" &&
		for event in push pull_request pull_request_target
		do
			test_expect_code 1 env GITHUB_ACTIONS=true GITHUB_EVENT_NAME=$event git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
			test_grep -F "\$(example)" report &&
			test_grep -F "tree.path-denied" report &&
			test_grep "it.s" report &&
			test_grep "tree.path-denied .*invalid path encoding or control character" report &&
			test_grep ! "found changes beyond" report &&
			test_grep ! "Impact: Checking stopped" report &&
			test_grep "checking commits: 0 passed, 1 failed" report || return 1
		done
	)
'

test_expect_success "pathspecs select commits before the limit and default to the upstream range" '
	git init paths &&
	(
		cd paths &&
		mkdir po &&
		echo base >po/README &&
		git add po/README &&
		git commit -s -m "l10n: base" &&
		git branch upstream &&
		git branch --set-upstream-to=upstream &&
		echo update >>po/README &&
		git commit -as -m "l10n: update" &&
		echo other >"po/other file" &&
		git add po &&
		git commit -s -m "l10n: other" &&
		git branch po/README &&
		MAX_COMMITS=1 git $HELPER check-commits $POT_NO -- po/README >report &&
		test_grep "checking commits: 1 passed" report &&
		test_grep ! "skipped" report &&
		git $HELPER check-commits $POT_NO upstream..HEAD -- po/README "po/other file" >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO upstream..HEAD -- po/missing >report &&
		test_grep "no commit checked" report &&
		git -C po $HELPER check-commits $POT_NO -- "R*" >report &&
		test_grep "checking commits: 1 passed" report &&
		git -C po $HELPER check-commits $POT_NO -- ":(top)po/other file" >report &&
		test_grep "checking commits: 1 passed" report
	)
'

test_expect_success "leading -- passes revision options and a second -- separates paths" '
	(
		cd paths &&
		git branch topic/base upstream &&
		git $HELPER check-commits $POT_NO -- -1 HEAD >report &&
		test_grep "checking commits: 1 passed" report &&
		git $HELPER check-commits $POT_NO -- --all >report &&
		test_grep "checking commits: 3 passed" report &&
		git $HELPER check-commits $POT_NO -- topic/base..HEAD >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO -- --all -- po/README >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO -- po/README -- >report &&
		test_grep "checking commits: 3 passed" report &&
		git $HELPER check-commits $POT_NO -- -- missing >report &&
		test_grep "no commit checked" report &&
		git $HELPER check-commits $POT_NO -- po/missing >report &&
		test_grep "no commit checked" report &&
		test_must_fail git $HELPER check-commits $POT_NO -- missing 2>err &&
		test_grep "missing" err
	)
'

test_expect_success "Cobra splits revisions and paths after parsing interspersed options" '
	(
		cd paths &&
		git $HELPER check-commits HEAD --force ^upstream $POT_NO -- po/README >report &&
		test_grep "checking commits: 1 passed" report &&
		git $HELPER check-commits upstream..HEAD $POT_NO -- >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO -- >report &&
		test_grep "checking commits: 2 passed" report
	)
'

test_expect_success "pathspecs preserve option-like names and zero prefixes" '
	(
		cd paths &&
		zeros=$(printf "%040d" 0) &&
		echo file >"po/$zeros..README" &&
		echo file >po/--force &&
		echo file >po/-- &&
		git add po &&
		git commit -s -m "l10n: unusual filenames" &&
		for file in "$zeros..README" --force --
		do
			git -C po $HELPER check-commits $POT_NO "$zeros..HEAD" -- "$file" >report &&
			test_grep "checking commits: 1 passed" report || return 1
		done
	)
'

test_expect_success "a path selects the whole commit including other PO files and outside paths" '
	(
		cd paths &&
		echo update >>po/README &&
		cat >po/fr.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: fr\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "hello"
		msgstr "bonjour"
		EOF
		echo outside >outside &&
		git add po outside &&
		git commit -s -m "l10n: mixed" &&
		test_expect_code 1 git -C po $HELPER check-commits $POT_NO --no-check-filter HEAD^..HEAD -- README >report &&
		test_grep "found changes beyond" report &&
		test_grep " - outside" report &&
		test_grep "fr.po@" report &&
		test_grep "checking commits: 0 passed, 1 failed" report
	)
'

test_expect_success "restored PO files get the same POT check from a subdirectory" '
	git init restored &&
	(
		cd restored &&
		mkdir po &&
		cat >po/fr.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: fr\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "hello"
		msgstr "bonjour"
		EOF
		git add po/fr.po &&
		git commit -s -m "l10n: add French translation" &&
		git rm po/fr.po &&
		git commit -s -m "l10n: remove French translation" &&
		git checkout HEAD^ -- po/fr.po &&
		git commit -s -m "l10n: restore French translation" &&
		echo invalid >bad.pot &&
		test_expect_code 2 git $HELPER check-commits --no-check-filter --pot-file="$PWD/bad.pot" HEAD~2..HEAD -- po/fr.po 2>root.err &&
		test_grep "failed to parse POT file" root.err &&
		test_expect_code 2 git -C po $HELPER check-commits --no-check-filter --pot-file="$PWD/bad.pot" HEAD~2..HEAD -- fr.po 2>sub.err &&
		test_grep "failed to parse POT file" sub.err
	)
'

test_expect_success "root checks PO content and unrelated paths together" '
	git init root-content &&
	(
		cd root-content &&
		mkdir po &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		echo outside >unrelated &&
		git add po unrelated &&
		git commit -s -m "l10n: root" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep "fr.po@" report &&
		test_grep " - unrelated$" report
	)
'

test_expect_success "merge checks novel content in history and inherited content only at the tip" '
	git init merge-content &&
	(
		cd merge-content &&
		echo "po/*.po filter=gettext-no-location" >.gitattributes &&
		git add .gitattributes &&
		git commit -m base &&
		common=$(git rev-parse HEAD) &&
		tree=$(git write-tree) &&
		p1=$(git commit-tree "$tree" -p "$common" -m "l10n: first") &&
		p2=$(git commit-tree "$tree" -p "$common" -m "l10n: second") &&
		mkdir po &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		git add po &&
		changed=$(git write-tree) &&
		merge=$(git commit-tree "$changed" -p "$p1" -p "$p2" -m "Merge topic" -m "Resolve translation.") &&
		test_expect_code 1 git $HELPER check-commits $POT_NO -- -1 "$merge" >report &&
		test_grep "fr.po@" report &&
		test_expect_code 1 git $HELPER check-commits $POT_NO --github-action-event=pull_request_target -- "$common..$merge" >report &&
		test_grep "fr.po@" report &&
		sed -n "/Range final changes:/,\$p" report >final &&
		test_grep "Range final changes: $common..$merge" final &&
		test_grep ! "fr.po@" final &&
		p3=$(git commit-tree "$changed" -p "$common" -m "l10n: third") &&
		head=$(GIT_COMMITTER_DATE="946684800 +0000" git commit-tree "$changed" -p "$p1" -p "$p2" -p "$p3" -m "Merge topics" -m "Take third translation.") &&
		short=$(echo "$head" | cut -c1-7) &&
		test_expect_code 1 git $HELPER check-commits $POT_NO -- -1 "$head" >report &&
		test_grep "checking commits: 1 passed" report &&
		sed -n "1,/checking commits:/p" report >history &&
		test_grep ! "fr.po@" history &&
		test $(grep -c "po/fr.po@$short.*header.structure" report) -eq 1 &&
		test_grep "po/fr.po@$short.*missing .*msgstr" report &&
		git $HELPER check-commits $POT_NO --policy=generic -- -1 "$head" >report &&
		test_grep ! "fr.po@" report &&
		test_expect_code 1 git $HELPER check-commits $POT_NO --github-action-event=pull_request_target -- "$common..$head" >report &&
		sed -n "/Range final changes:/,\$p" report >final &&
		test_grep "fr.po@$short" final &&
		test_grep "4 of 4 commits checked, 1 final path" report
	)
'

test_expect_success "deleting TEAMS is a violation without reading the deleted file" '
	git init delete-teams &&
	(
		cd delete-teams &&
		mkdir po &&
		echo "Language:	fr" >po/TEAMS &&
		git add po &&
		git commit -s -m "l10n: teams" &&
		git rm po/TEAMS &&
		git commit -s -m "l10n: remove teams" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "cannot delete po/TEAMS" report &&
		test_grep ! "fail to checkout" report
	)
'

test_expect_success "merge checks inherited TEAMS once even when unchanged from first parent" '
	git init inherited-teams &&
	(
		cd inherited-teams &&
		git commit --allow-empty -m base &&
		base=$(git rev-parse HEAD) &&
		mkdir po &&
		printf "Language:\tzz (Existing)\nBadKey:\tmalformed\n" >po/TEAMS &&
		git add po &&
		git commit -s -m "l10n: existing team" &&
		tree=$(git rev-parse HEAD^{tree}) &&
		other=$(git commit-tree "$base^{tree}" -p "$base" -m other) &&
		third=$(git commit-tree "$base^{tree}" -p "$base" -m third) &&
		merge=$(git commit-tree "$tree" -p HEAD -p "$other" -p "$third" -m "Merge topics" -m "Keep current teams.") &&
		test_expect_code 1 git $HELPER check-commits $POT_NO "$merge^!" >report &&
		grep "bad syntax at po/TEAMS:2 (unknown key" report >findings &&
		test_line_count = 1 findings &&
		test_grep ! "needs a valid Leader" report
	)
'

test_done
