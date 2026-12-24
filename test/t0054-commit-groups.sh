#!/bin/sh

test_description="translation grouping and mailmap"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"
. "$TEST_DIRECTORY/lib/lib-signed-commit.sh"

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

test_done
