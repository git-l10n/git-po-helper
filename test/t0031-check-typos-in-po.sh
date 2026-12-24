#!/bin/sh

test_description="check typos in po files"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions --report-typos=warn --report-file-locations=none"
POT_NO="--pot-file=no"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	test -f workdir/po/git.pot
'

test_expect_success "mixed fixture advice follows direct and historical grouping" '
	cat >mixed <<-\EOF &&
	15: foo: expected "foo", found "bar"
	15: mismatched patterns: --force
	>> msgid: foo --force
	>> msgstr: bar

	EOF
	expect_typo_rows WARNING fr.po@rev <mixed >history &&
	expect_typo_rows WARNING po/fr.po <mixed >direct &&
	grep "^ Fix:" history >actual &&
	echo " Fix: Restore the expected literals and review any other mismatches." >expect &&
	test_cmp expect actual &&
	grep "^ Fix:" direct >actual &&
	echo " Fix: Check whether the highlighted patterns changed unintentionally." >>expect &&
	test_cmp expect actual
'

test_expect_success "mismatched shell variables" '
	cat >workdir/po/zh_CN.po <<-\EOF &&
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

	git -C workdir $HELPER check-po $POT_NO po/zh_CN.po >out 2>&1 &&

	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-\EOF &&
	ℹ️ PO filter (.gitattributes, index)
	 INFO [po/zh_CN.po] location comment contains line number: [po/zh_CN.po@index:158] entry 1 (msgid "Huh (%s)?"): "add-interactive.c:382"
	 Fix: Use file-only location comments consistently or remove them all.
	⚠️ msgid/msgstr pattern check
	EOF
	expect_shell_typos WARNING po/zh_CN.po >>expect &&
	cat >>expect <<-\EOF &&

	Translation statistics

	File Translated Fuzzy Untranslated
	po/zh_CN.po 2 0 0

	Summary

	Check Result
	Files 1 checked, 1 passed
	Syntax 1 passed
	Warnings 2
	Pattern checks 2 warnings

	✅ Result: PASSED WITH WARNINGS
	EOF

	test_cmp expect actual
'

test_expect_success "group visible file checks and share suggestions within each file" '
	(
		cd workdir &&
		mkdir second clean &&
		cp po/zh_CN.po second &&
		sed "/^$/q" po/zh_CN.po >clean/zh_CN.po &&
		printf "msgid \"example\"\nmsgstr \"示例\"\n" >>clean/zh_CN.po &&
		git $HELPER check-po $POT_NO --no-check-filter po/zh_CN.po clean second po/zh_CN.po >out 2>&1 &&
		sed -n "/^1\. File checks$/p; /\.po$/p" out >groups &&
		printf "%s\n" "1. File checks" po/zh_CN.po second/zh_CN.po >expected &&
		test_cmp expected groups &&
		test $(grep -c "Fix: Check whether" out) = 2 &&
		test $(grep -c "mismatched patterns:" out) = 4 &&
		test_grep "Pattern checks .*4 warnings" out &&
		test_grep "^2\. Translation statistics$" out &&
		test_grep "^Total  *5  *0  *0$" out &&
		test_grep "^3\. Summary$" out &&
		git $HELPER check-po $POT_NO --no-check-filter -v po/zh_CN.po second >out 2>&1 &&
		test $(grep -c "Fix: Check whether" out) = 4 &&
		test $(grep -c "mismatched patterns:" out) = 4 &&
		test_grep "Pattern checks .*4 warnings" out &&
		git $HELPER check-po $POT_NO --no-check-filter clean ./clean/zh_CN.po >out 2>&1 &&
		test_grep ! "File checks" out &&
		test_grep "^1\. " out
	)
'

test_expect_success "trash variables in msgStr (--typos=error)" '
	cat >workdir/po/zh_CN.po <<-\EOF &&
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

	msgid "exit code %d from %s is < 0 or >= 128"
	msgstr "命令 $command 的退出码 $res 应该 < 0 或 >= 128"

	EOF

	test_must_fail git -C workdir $HELPER \
		check-po $POT_NO --report-typos=error po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-\EOF &&
	ℹ️ PO filter (.gitattributes, index)
	 INFO [po/zh_CN.po] location comment contains line number: [po/zh_CN.po@index:158] entry 1 (msgid "Huh (%s)?"): "add-interactive.c:382"
	 Fix: Use file-only location comments consistently or remove them all.
	❌ msgid/msgstr pattern check
	EOF
	expect_typo_rows ERROR po/zh_CN.po >>expect <<-\EOF &&
	15: mismatched patterns: $command, $res
	>> msgid: exit code %d from %s is < 0 or >= 128
	>> msgstr: 命令 $command 的退出码 $res 应该 < 0 或 >= 128

	EOF
	cat >>expect <<-\EOF &&

	Translation statistics

	File Translated Fuzzy Untranslated
	po/zh_CN.po 1 0 0

	Summary

	Check Result
	Files 1 checked, 1 failed
	Syntax 1 passed
	Errors 1
	Pattern checks 1 error

	Failures

	- po/zh_CN.po: 1 pattern issue

	❌ Result: FAILED
	EOF

	test_cmp expect actual
'

test_expect_success "check typos of mismatched constant strings" '
	cat >workdir/po/zh_CN.po <<-\EOF &&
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

	msgid "ignore invalid color %.*s in log.graphColors"
	msgstr "忽略 log.graphColorss 中无效的颜色 %.*s"

	msgid "invalid color %s in color.blame.repeatedLines"
	msgstr "color.blame.repeatedlines 中无效的颜色值 %s"

	msgid "check settings of config_variable"
	msgstr "检查配置变量的设置"

	msgid "CHERRY_PICK_HEAD exists"
	msgstr "已存在 CHERRY_PICK_HEADS"

	msgid "check settings of <config_variable>"
	msgstr "检查 <配置变量> 的设置"

	msgid "check settings of [config_variable]"
	msgstr "检查 [配置变量] 的设置"

	msgid "checking config.variables (one command)"
	msgid_plural "checking config.variables (%d commands)"
	msgstr[0] "检查 配置.变量（一条命令）"
	msgstr[1] "检查 配置.变量（%d 条命令）"

	msgid "git rebase--interactive [options]"
	msgstr "git rebase --interactive [参数]"

	msgid "git-credential--helper [options]"
	msgstr "git-credential-helper [参数]"
	EOF

	git -C workdir $HELPER check-po $POT_NO po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-\EOF &&
	ℹ️ PO filter (.gitattributes, index)
	 INFO [po/zh_CN.po] location comment contains line number: [po/zh_CN.po@index:158] entry 1 (msgid "Huh (%s)?"): "add-interactive.c:382"
	 Fix: Use file-only location comments consistently or remove them all.
	⚠️ msgid/msgstr pattern check
	EOF
	expect_typo_rows WARNING po/zh_CN.po >>expect <<-\EOF &&
	15: mismatched patterns: log.graphColors, log.graphColorss
	>> msgid: ignore invalid color %.*s in log.graphColors
	>> msgstr: 忽略 log.graphColorss 中无效的颜色 %.*s

	18: mismatched patterns: color.blame.repeatedLines, color.blame.repeatedlines
	>> msgid: invalid color %s in color.blame.repeatedLines
	>> msgstr: color.blame.repeatedlines 中无效的颜色值 %s

	21: mismatched patterns: config_variable
	>> msgid: check settings of config_variable
	>> msgstr: 检查配置变量的设置

	24: revision: expected "CHERRY_PICK_HEAD", found "CHERRY_PICK_HEADS"
	>> msgid: CHERRY_PICK_HEAD exists
	>> msgstr: 已存在 CHERRY_PICK_HEADS

	33: msgstr[0] mismatched patterns: config.variables
	>> msgid: checking config.variables (one command)
	>> msgstr: 检查 配置.变量（一条命令）

	33: msgstr[1] mismatched patterns: config.variables
	>> msgid: checking config.variables (%d commands)
	>> msgstr: 检查 配置.变量（%d 条命令）

	38: mismatched patterns: --interactive, git rebase--interactive
	>> msgid: git rebase--interactive [options]
	>> msgstr: git rebase --interactive [参数]

	41: mismatched patterns: git-credential--helper, git-credential-helper
	>> msgid: git-credential--helper [options]
	>> msgstr: git-credential-helper [参数]

	EOF
	cat >>expect <<-\EOF &&

	Translation statistics

	File Translated Fuzzy Untranslated
	po/zh_CN.po 9 0 0

	Summary

	Check Result
	Files 1 checked, 1 passed
	Syntax 1 passed
	Warnings 8
	Pattern checks 8 warnings

	✅ Result: PASSED WITH WARNINGS
	EOF
	test_cmp expect actual
'

test_expect_success "check typos of mismatched options" '
	cat >workdir/po/zh_CN.po <<-\EOF &&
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

	msgid "--reject and --3way cannot be used together."
	msgstr "--reject 和 -3way 不能同时使用。"

	msgid "mark new files with `git add --intent-to-add`"
	msgstr "使用命令 `git add --intent-to-addd` 标记新增文件"

	msgid "equivalent to --word-diff=color --word-diff-regex=<regex>"
	msgstr "相当于 --word-diff=color --word-diff-regex=正则"
	EOF

	git -C workdir $HELPER check-po $POT_NO po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-\EOF &&
	ℹ️ PO filter (.gitattributes, index)
	 INFO [po/zh_CN.po] location comment contains line number: [po/zh_CN.po@index:158] entry 1 (msgid "Huh (%s)?"): "add-interactive.c:382"
	 Fix: Use file-only location comments consistently or remove them all.
	⚠️ msgid/msgstr pattern check
	EOF
	expect_typo_rows WARNING po/zh_CN.po >>expect <<-\EOF &&
	15: mismatched patterns: --3way
	>> msgid: --reject and --3way cannot be used together.
	>> msgstr: --reject 和 -3way 不能同时使用。

	18: mismatched patterns: --intent-to-add, --intent-to-addd
	>> msgid: mark new files with `git add --intent-to-add`
	>> msgstr: 使用命令 `git add --intent-to-addd` 标记新增文件

	21: mismatched patterns: --word-diff-regex, --word-diff-regex=<...>
	>> msgid: equivalent to --word-diff=color --word-diff-regex=<regex>
	>> msgstr: 相当于 --word-diff=color --word-diff-regex=正则

	EOF
	cat >>expect <<-\EOF &&

	Translation statistics

	File Translated Fuzzy Untranslated
	po/zh_CN.po 3 0 0

	Summary

	Check Result
	Files 1 checked, 1 passed
	Syntax 1 passed
	Warnings 3
	Pattern checks 3 warnings

	✅ Result: PASSED WITH WARNINGS
	EOF

	test_cmp expect actual
'

test_expect_success "report initial letter case mismatches by severity" '
	cat >workdir/po/sv.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Report-Msgid-Bugs-To: Git Mailing List <git@vger.kernel.org>\n"
	"POT-Creation-Date: 2021-03-04 22:41+0800\n"
	"PO-Revision-Date: 2021-03-04 22:41+0800\n"
	"Last-Translator: Automatically generated\n"
	"Language-Team: none\n"
	"Language: sv\n"
	"MIME-Version: 1.0\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Plural-Forms: nplurals=2; plural=(n != 1);\n"

	msgid "unable to add additional attribute"
	msgstr "Kunde inte lägga till ytterligare attribut"

	msgid "one file"
	msgid_plural "many files"
	msgstr[0] "En fil"
	msgstr[1] "många filer"
	EOF

	git -C workdir $HELPER check-po $POT_NO --no-check-filter --report-typos=error po/sv.po >out 2>&1 &&
	! grep "initial letter case mismatch" out &&
	git -C workdir $HELPER check-po $POT_NO --no-check-filter --check-initial-letter-case=false --report-typos=error po/sv.po >out 2>&1 &&
	! grep "initial letter case mismatch" out &&
	git -C workdir $HELPER check-po $POT_NO --no-check-filter --check-initial-letter-case --report-typos=none po/sv.po >out 2>&1 &&
	! grep "msgid/msgstr pattern check" out &&

	expect_typo_rows WARNING po/sv.po >expect <<-\EOF &&
	15: initial letter case mismatch
	>> msgid: unable to add additional attribute
	>> msgstr: Kunde inte lägga till ytterligare attribut

	18: msgstr[0] initial letter case mismatch
	>> msgid: one file
	>> msgstr: En fil

	EOF
	git -C workdir $HELPER check-po $POT_NO --no-check-filter --check-initial-letter-case --report-typos=warn po/sv.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	sed -n "/^ WARNING /,/^ Fix: /p" actual >diagnostics &&
	test_cmp expect diagnostics &&

	test_must_fail git -C workdir $HELPER check-po $POT_NO --no-check-filter --check-initial-letter-case --report-typos=error po/sv.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	sed -n "/^ ERROR /,/^ Fix: /p" actual >diagnostics &&
	sed "s/^ WARNING / ERROR /" expect >expect-error &&
	test_cmp expect-error diagnostics
'

test_expect_success "check-commits also checks initial letter case only on request" '
	git -C workdir add po/sv.po &&
	test_tick &&
	git -C workdir commit -s -m "l10n: update Swedish translation" &&
	git -C workdir $HELPER check-commits $POT_NO --no-check-filter --report-typos=error HEAD^..HEAD >out 2>&1 &&
	! grep "initial letter case mismatch" out &&
	test_must_fail git -C workdir $HELPER check-commits $POT_NO --no-check-filter --check-initial-letter-case --report-typos=error HEAD^..HEAD >out 2>&1 &&
	test_grep "ERROR.*initial letter case mismatch" out
'

test_expect_success "both checkers apply the report mode to a changed config value" '
	sed "/^$/q" workdir/po/sv.po >header &&
	cat header - >workdir/po/sv.po <<-\EOF &&
	msgid "Use checkout.defaultRemote=origin"
	msgstr "Använd checkout.defaultRemote=ursprung"
	EOF
	git -C workdir add po/sv.po &&
	git -C workdir commit -s -m "l10n: update Swedish config example" &&
	for command in check-po check-commits
	do
		case $command in
		check-po) input=po/sv.po ;;
		check-commits) input=HEAD^..HEAD ;;
		esac &&
		git -C workdir $HELPER $command $POT_NO --no-check-filter --report-typos=none "$input" >out 2>&1 &&
		! grep "msgid/msgstr pattern check" out &&
		git -C workdir $HELPER $command $POT_NO --no-check-filter --report-typos=warn "$input" >out 2>&1 &&
		test_grep "WARNING.*checkout.defaultRemote value$" out &&
		test_must_fail git -C workdir $HELPER $command $POT_NO --no-check-filter --report-typos=error "$input" >out 2>&1 &&
		test_grep "ERROR.*checkout.defaultRemote value$" out || return 1
	done
'

test_expect_success 'version and manual references follow the Git policy and typo mode' '
	mkdir po &&
	cat >po/.gitattributes <<-\EOF &&
	*.po filter=gettext-no-location
	EOF
	cat >valid <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: fr\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Plural-Forms: nplurals=2; plural=n > 1;\n"

	msgid "Requires cURL < 7.22.0"
	msgstr "Nécessite cURL < 7.44.0"

	msgid "See git-pull(1)"
	msgstr "Voir git-push(1)"
	EOF
	sed "s/^msgstr .*/msgstr \"\"/" valid >git.pot &&
	cp valid po/fr.po &&
	git add po/.gitattributes &&
	git commit -s -m "l10n: configure PO filter" &&
	git add po/fr.po &&
	for pot in no git.pot
	do
		git-po-helper check-po --pot-file=$pot --report-typos=none po/fr.po >out 2>&1 &&
		test_grep ! "literal\." out &&
		git-po-helper check-po --pot-file=$pot --report-typos=warn po/fr.po >out 2>&1 &&
		test_grep "WARNING.*literal.version" out &&
		test_grep "WARNING.*literal.manpage" out || return 1
	done &&
	for edit in "s/Git/Git/" "s/Version: Git/Version: Other/" "/Project-Id-Version/d"
	do
		sed "$edit" valid >po/fr.po &&
		test_expect_code 1 git-po-helper check-po --pot-file=no --report-typos=error po/fr.po >out 2>&1 &&
		test_grep "ERROR.*literal.version" out &&
		test_grep "ERROR.*literal.manpage" out || return 1
	done &&
	sed "s/Version: Git/Version: Other/" valid >po/fr.po &&
	git-po-helper check-po --policy=generic --pot-file=no --report-typos=error po/fr.po >out 2>&1 &&
	test_grep ! "literal\." out
'

test_expect_success 'ranges check both literals with local and CI report defaults' '
	cp valid po/fr.po &&
	git add po &&
	git commit -s -m "l10n: add French examples" &&
	unset GITHUB_ACTIONS GITHUB_EVENT_NAME CI &&
	test_expect_code 1 git-po-helper check-commits --pot-file=no HEAD^..HEAD >out 2>&1 &&
	test_grep "ERROR.*literal.version" out &&
	test_grep "ERROR.*literal.manpage" out &&
	for event in push pull_request_target
	do
		GITHUB_ACTIONS=true git-po-helper check-commits --github-action-event=$event \
			--pot-file="$PWD/git.pot" HEAD^..HEAD >out 2>&1 &&
		test_grep "WARNING.*literal.version" out &&
		test_grep "WARNING.*literal.manpage" out || return 1
	done
'

test_done
