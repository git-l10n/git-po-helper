#!/bin/sh

test_description="team history and signature verification"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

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

. "$TEST_DIRECTORY/lib/lib-signed-commit.sh"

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

test_done
