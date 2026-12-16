#!/bin/sh

test_description="test git-po-helper check-commits in partial clone"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions --report-typos=warn"
POT_NO="--pot-file=no"

test_expect_success "setup" '
	git clone --mirror "$PO_HELPER_TEST_REPOSITORY" bare.git &&
	(
		cd bare.git &&
		git config uploadpack.allowFilter true &&
		git config uploadpack.allowAnySHA1InWant true
	) &&

	git clone bare.git workdir &&

	(
		cd workdir &&
		git switch po-2.31.1 &&
		test_tick &&
		git tag -m v1 v1 &&
		git push origin --tags
	)
'

test_expect_success "create po/zh_CN with typos" '
	(
		cd workdir &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Report-Msgid-Bugs-To: Git Mailing List <git@vger.kernel.org>\n"
		"POT-Creation-Date: 2021-03-04 22:41+0800\n"
		"PO-Revision-Date: 2021-03-04 22:41+0800\n"
		"Last-Translator: Automatically generated\n"
		"Language-Team: none\n"
		"Language: zh_CN\n"
		"MIME-Version: 1.0\n"
		"Content-Type: text/plain; charset=UTF-8\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Plural-Forms: nplurals=2; plural=(n != 1);\n"

		msgid "exit code $res from $command is < 0 or >= 128"
		msgstr "命令的退出码res 应该 < 0 或 >= 128"

		msgid ""
		"Unable to find current ${remote_name}/${branch} revision in submodule path "
		"${sm_path}"
		msgstr ""
		"无法在子模块路径 sm_path 中找到当前的 远程/分支 版本"
		EOF

		git add "po/zh_CN.po" &&
		test_tick &&
		git commit -s -m "l10n: add po/zh_CN" &&
		git tag -m v2 v2 &&
		git push origin --tags HEAD
	)
'
test_expect_success "creater partial clone" '
	git clone \
		--progress \
		--mirror \
		--filter=blob:none \
		--no-local \
		bare.git \
		partial-clone.git &&
	ls partial-clone.git/objects/pack/*.promisor >out &&
	make_user_friendly_and_stable_output <out |
		sed -e "s/pack-[0-9a-f]*.promisor/pack-<OID>.promisor/" >actual &&
	cat >expect <<-EOF &&
	partial-clone.git/objects/pack/pack-<OID>.promisor
	EOF
	test_cmp actual expect
'

cat >expect <<-\EOF
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
⚠️ msgid/msgstr pattern check
 WARNING [zh_CN.po@rev] mismatched patterns: $command, $res
 WARNING [zh_CN.po@rev] >> msgid: exit code $res from $command is < 0 or >= 128
 WARNING [zh_CN.po@rev] >> msgstr: 命令的退出码res 应该 < 0 或 >= 128
 WARNING [zh_CN.po@rev]
 WARNING [zh_CN.po@rev] mismatched patterns: $branch, $remote_name, $sm_path, sm_path
 WARNING [zh_CN.po@rev] >> msgid: Unable to find current ${remote_name}/${branch} revision in submodule path ${sm_path}
 WARNING [zh_CN.po@rev] >> msgstr: 无法在子模块路径 sm_path 中找到当前的 远程/分支 版本
 WARNING [zh_CN.po@rev]
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
INFO: checking commits: 1 passed.
EOF

check_prefetch_fallback () {
	git clone --mirror --filter=blob:none --no-local bare.git "retry$1.git" &&
	(
		cd "retry$1.git" &&
		mkdir bin &&
		write_script bin/git <<-\EOF &&
		case "$1:$2:$3" in
		-c:fetch.negotiationAlgorithm=noop:fetch)
			exit 1 ;;
		cat-file:-e:*:po/zh_CN.po)
			test "$BLOCK_PO" = yes && exit 1 ;;
		esac
		exec "$REAL_GIT" "$@"
		EOF
		REAL_GIT=$(command -v git) &&
		PATH="$PWD/bin:$PATH" &&
		export REAL_GIT PATH &&
		helper="$TEST_TARGET_DIRECTORY/git-po-helper" &&
		for block in yes no
		do
			if test "$block" = yes
			then
				code=2
			else
				code=0
			fi &&
			test_expect_code "$code" env BLOCK_PO="$block" "$helper" check-commits $1 $POT_NO \
				--no-check-filter --report-typos=warn v1..v2 >out 2>err &&
			test_must_be_empty out &&
			test "$2" = "$(grep -c "^WARNING: fail to fetch missing blob in batch" err)" &&
			test "$3" = "$(grep -c "^INFO: Continuing with on-demand object retrieval" err)" &&
			if test "$block" = yes
			then
				test_grep "fail to checkout" err
			elif test "$3" = 1
			then
				test_grep "checking commits: 1 passed" err
			fi || return 1
		done
	)
}

test_expect_success "batch fetch failure permits lazy recovery but not an unreadable PO" '
	check_prefetch_fallback "" 1 1 &&
	check_prefetch_fallback -q 1 0 &&
	check_prefetch_fallback -qq 0 0 &&
	check_prefetch_fallback -v 1 1
'

test_expect_success "check-commits show typos" '
	git -C partial-clone.git $HELPER \
		check-commits $POT_NO --no-check-filter v1..v2 >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

cat >expect <<-\EOF
INFO: no missing blobs of po/* in partial clone
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
❌ msgid/msgstr pattern check
 ERROR [zh_CN.po@rev] mismatched patterns: $command, $res
 ERROR [zh_CN.po@rev] >> msgid: exit code $res from $command is < 0 or >= 128
 ERROR [zh_CN.po@rev] >> msgstr: 命令的退出码res 应该 < 0 或 >= 128
 ERROR [zh_CN.po@rev]
 ERROR [zh_CN.po@rev] mismatched patterns: $branch, $remote_name, $sm_path, sm_path
 ERROR [zh_CN.po@rev] >> msgid: Unable to find current ${remote_name}/${branch} revision in submodule path ${sm_path}
 ERROR [zh_CN.po@rev] >> msgstr: 无法在子模块路径 sm_path 中找到当前的 远程/分支 版本
 ERROR [zh_CN.po@rev]
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
INFO: checking commits: 0 passed, 1 failed.
ERROR: check-commits command failed
EOF

test_expect_success "check-commits show typos (--typos=error)" '
	test_must_fail git -C partial-clone.git $HELPER \
		check-commits $POT_NO --no-check-filter --report-typos=error v1..v2 >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "update po/TEAMS" '
	(
		cd workdir &&
		echo >>po/TEAMS &&
		git add -u &&
		test_tick &&
		git commit -s -m "l10n: TEAMS: update for test" &&
		git tag -m v3 v3 &&
		git push origin --tags HEAD
	)
'

cat >expect <<-\EOF
❌ Changes outside po/
 ERROR commit <OID>: bad syntax at po/TEAMS:79 (unknown key "Respository"): Respository:    https://github.com/l10n-tw/git-po
 ERROR commit <OID>: bad syntax at po/TEAMS:80 (need two tabs between k/v): Leader:     Yi-Jyun Pan <pan93412 AT gmail.com>
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
⚠️ msgid/msgstr pattern check
 WARNING [zh_CN.po@rev] mismatched patterns: $command, $res
 WARNING [zh_CN.po@rev] >> msgid: exit code $res from $command is < 0 or >= 128
 WARNING [zh_CN.po@rev] >> msgstr: 命令的退出码res 应该 < 0 或 >= 128
 WARNING [zh_CN.po@rev]
 WARNING [zh_CN.po@rev] mismatched patterns: $branch, $remote_name, $sm_path, sm_path
 WARNING [zh_CN.po@rev] >> msgid: Unable to find current ${remote_name}/${branch} revision in submodule path ${sm_path}
 WARNING [zh_CN.po@rev] >> msgstr: 无法在子模块路径 sm_path 中找到当前的 远程/分支 版本
 WARNING [zh_CN.po@rev]
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
INFO: checking commits: 1 passed, 1 failed.
ERROR: check-commits command failed
EOF

test_expect_success "check-commits show typos and TEAMS file" '
	git -C partial-clone.git fetch &&
	test_must_fail git -C partial-clone.git $HELPER \
		check-commits $POT_NO --no-check-filter v1..v3 >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_done
