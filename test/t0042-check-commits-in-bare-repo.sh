#!/bin/sh

test_description="test git-po-helper check-commits in bare repo"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions --report-typos=warn"
POT_NO="--pot-file=no"

stable_commit_output () {
	make_user_friendly_and_stable_output |
	sed -e "/^INFO: Range history: /d" \
		-e "/^INFO: Range final changes: /d" \
		-e "/^INFO: Range coverage: /d"
}

test_expect_success "setup" '
	git clone --mirror "$PO_HELPER_TEST_REPOSITORY" repo.git &&
	git clone repo.git workdir &&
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

cat >expect <<-\EOF
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
⚠️ msgid/msgstr pattern check
EOF
expect_shell_typos WARNING zh_CN.po@rev >>expect
cat >>expect <<-\EOF
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
INFO: checking commits: 1 passed.
✅ Result: PASSED WITH WARNINGS
EOF

test_expect_success "check-commits show typos" '
	git -C repo.git $HELPER check-commits $POT_NO --no-check-filter v1..v2 >out 2>&1 &&
	stable_commit_output <out >actual &&
	test_cmp expect actual
'

cat >expect <<-\EOF
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
❌ msgid/msgstr pattern check
EOF
expect_shell_typos ERROR zh_CN.po@rev >>expect
cat >>expect <<-\EOF
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
INFO: checking commits: 0 passed, 1 failed.
❌ Result: FAILED
EOF

test_expect_success "check-commits show typos (--typos=error)" '
	test_must_fail git -C repo.git $HELPER \
		check-commits $POT_NO --no-check-filter --report-typos=error v1..v2 >out 2>&1 &&
	stable_commit_output <out >actual &&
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
❌ Team configuration
 ERROR commit <OID>: bad syntax at po/TEAMS:83 (unknown key "Respository"): Respository:    https://github.com/l10n-tw/git-po
 ERROR commit <OID>: bad syntax at po/TEAMS:84 (need two tabs between k/v): Leader:     Yi-Jyun Pan <pan93412 AT gmail.com>
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
⚠️ msgid/msgstr pattern check
EOF
expect_shell_typos WARNING zh_CN.po@rev >>expect
cat >>expect <<-\EOF
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
INFO: checking commits: 1 passed, 1 failed.
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po@rev] 2 translated messages.
⚠️ msgid/msgstr pattern check
EOF
expect_shell_typos WARNING zh_CN.po@rev >>expect
cat >>expect <<-\EOF
❌ Result: FAILED
EOF

test_expect_success "check-commits show typos and TEAMS file" '
	test_must_fail git -C repo.git $HELPER check-commits $POT_NO --no-check-filter v1..v3 >out 2>&1 &&
	stable_commit_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "pathspec skips the unrelated TEAMS commit in a bare repository" '
	git -C repo.git $HELPER check-commits $POT_NO --no-check-filter v1..v3 -- po/zh_CN.po >report &&
	test_grep "checking commits: 1 passed" report &&
	test_grep ! "Team configuration" report
'

test_expect_success "PR signers use only the base mailmap in a bare repository" '
	git init signers &&
	(
		cd signers &&
		echo "Alice <alice@example.org> <alias@example.org>" >.mailmap &&
		git add .mailmap &&
		git commit -m base &&
		git tag base &&
		git commit --allow-empty --author="Alice <alice@example.org>" -m "l10n: alias" \
			-m "Signed-off-by: Alias <alias@example.org>" &&
		git tag alias &&
		git commit --allow-empty --author="Alice <alice@example.org>" -m "l10n: unrelated" \
			-m "Signed-off-by: Other <other@example.org>" &&
		git tag other &&
		echo "Alice <alice@example.org> <other@example.org>" >.mailmap &&
		git commit -am "change mapping"
	) &&
	git clone --bare signers signs.git &&
	(
		cd signs.git &&
		pr=--github-action-event=pull_request &&
		git $HELPER check-commits $POT_NO $pr base..alias >out &&
		test_grep ! "signoff.review" out &&
		test_expect_code 1 git $HELPER check-commits $POT_NO $pr --no-use-mailmap base..alias >out &&
		test_grep "signoff.review" out &&
		test_expect_code 1 git -c mailmap.file=../signers/.mailmap $HELPER check-commits $POT_NO \
			--github-action-event=pull_request_target alias..other >out &&
		test_grep "signoff.review" out &&
		test_grep ! "other@example.org" out &&
		git $HELPER check-commits $POT_NO --github-action-event=push alias..other >out &&
		test_grep ! "signoff.review" out
	)
'

test_done
