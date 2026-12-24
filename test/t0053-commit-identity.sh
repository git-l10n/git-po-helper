#!/bin/sh

test_description="identity and trailer diagnostics"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	test -f workdir/po/git.pot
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

test_done
