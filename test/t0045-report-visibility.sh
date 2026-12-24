#!/bin/sh

test_description="visibility and exit codes for direct and nested PO diagnostics"

. ./lib/test-lib.sh

test_expect_success "commit with a location, typo, long subject and trailer warning" '
	git init repo &&
	(
		cd repo &&
		git commit --allow-empty -m initial &&
		mkdir po &&
		echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: zh_CN\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		#: file.c:42
		msgid ""
		"exit code $res from $command is < 0 or >= 128"
		msgstr "命令的退出码res 应该 < 0 或 >= 128"
		EOF
		git add po/zh_CN.po po/.gitattributes &&
		git commit -s -m "l10n: update the Chinese translation for a recent change" \
			-m "Reviewed-by: Bob <noreply@example.org>"
	)
'

run_check () {
	code=$1 &&
	shift &&
	test_expect_code "$code" git -C repo po-helper --no-special-gettext-versions \
		"$command" --pot-file="${report_pot:-no}" "$@" "$input" >out 2>err &&
	report=out &&
	if test "$code" = 2
	then
		test_grep ! -E "^(✅|❌) Result:" err
	else
		test_must_be_empty err
	fi
}

expect_result () {
	test "$(grep -c "Result:" "$report")" = 1 &&
	test "$(tail -1 "$report")" = "$1" &&
	test_grep ! "check-po command failed" "$report"
}

check_policies () {
	default_code=1 default_level=ERROR &&
	if test "$GITHUB_ACTIONS" = true
	then
		default_code=0 default_level=WARNING
	fi &&
	run_check "$default_code" --no-check-filter &&
	test_grep "$default_level .*mismatched patterns" "$report" &&
	test_grep ! "PO filter" "$report" &&
	run_check 1 --report-typos=none &&
	test_grep "ERROR .*location comment contains line number" "$report" &&
	test_grep ! "msgid/msgstr pattern check" "$report" &&
	run_check 0 --report-typos=none --report-file-locations=none &&
	test_grep "INFO .*location comment contains line number" "$report" &&
	test_grep ! "msgid/msgstr pattern check" "$report" &&
	run_check 1 --report-typos=error --report-file-locations=warn &&
	test_grep "WARNING .*location comment contains line number" "$report" &&
	test_grep "ERROR .*mismatched patterns" "$report" &&
	run_check 1 --report-typos=warn --report-file-locations=error &&
	test_grep "ERROR .*location comment contains line number" "$report" &&
	test_grep "WARNING .*mismatched patterns" "$report"
}

test_expect_success "folded msgid uses the PO line and keeps the historical revision" '
	command=check-po input=po/zh_CN.po &&
	run_check 1 --no-check-filter --report-typos=error &&
	test_grep "\[po/zh_CN.po:9\] .*mismatched patterns" "$report" &&
	command=check-commits input=HEAD^..HEAD &&
	for format in text markdown
	do
		run_check 1 --format="$format" --no-check-filter --report-typos=error &&
		test_grep "zh_CN.po@[0-9a-f][0-9a-f]*:9\].*mismatched patterns" "$report" || return 1
	done
'

test_expect_success "report defaults and overrides in local and Actions environments" '
	(
		unset GITHUB_EVENT_NAME &&
		export GITHUB_ACTIONS &&
		for GITHUB_ACTIONS in false true
		do
			command=check-po input=po/zh_CN.po &&
			check_policies &&
			command=check-commits input=HEAD^..HEAD &&
			check_policies || return 1
		done
	)
'

test_expect_success "quiet mode filters trailer warnings but preserves section levels" '
	command=check-commits input=HEAD^..HEAD &&
	for mode in "" -q -qq -v
	do
		run_check 0 $mode --report-typos=warn --report-file-locations=none &&
		test_grep "INFO .*location comment contains line number" "$report" &&
		test_grep "WARNING .*mismatched patterns" "$report" &&
		test_grep "WARNING .*subject length" "$report" &&
		if test "$mode" = -qq
		then
			test_grep ! "Reviewed-by" "$report"
		else
			test_grep "WARNING .*Reviewed-by" "$report"
		fi || return 1
	done
'

test_expect_success "index error dominates a violation and a warning" '
	command=check-po input=po/zh_CN.po &&
	sed "s/Language: zh_CN/Language: fr/" repo/po/zh_CN.po >repo/po/fr.po &&
	git -C repo add po/fr.po &&
	git -C repo rm --cached po/zh_CN.po &&
	for policy in none warn error
	do
		run_check 2 --report-typos=error --report-file-locations=$policy &&
		test_grep "ERROR .*No stage-0 index entry" err &&
		test_grep "ERROR .*mismatched patterns" "$report" || return 1
	done &&
	run_check 2 --report-typos=error --report-file-locations=warn po/fr.po &&
	test_grep "WARNING .*location comment contains line number" "$report" &&
	test_grep "ERROR .*No stage-0 index entry" err &&
	test_grep "ERROR .*mismatched patterns" "$report"
'

test_expect_success "repair the index and translation independently" '
	command=check-po input=po/zh_CN.po &&
	run_check 2 --report-typos=error --report-file-locations=warn &&
	expect_result "❌ Result: INCOMPLETE" &&
	test_grep "^Files  *1 checked, 1 incomplete$" out &&
	test_grep "^Errors  *1$" out &&
	test_grep "^Execution errors  *1$" out &&
	test_grep "^  *ERROR.*No stage-0" err &&
	test_grep "^- po/zh_CN.po: 1 pattern issue, 1 execution error (index)$" out &&
	git -C repo add po/zh_CN.po &&
	run_check 1 --report-typos=error --report-file-locations=warn &&
	expect_result "❌ Result: FAILED" &&
	test_grep "^Files  *1 checked, 1 failed$" out &&
	test_grep ! "execution error" out &&
	test_grep ! "No stage-0 index entry" "$report" &&
	test_grep "ERROR .*mismatched patterns" "$report" &&
	sed "s/命令的退出码res/\$command 的退出码 \$res/" repo/po/zh_CN.po >fixed &&
	mv fixed repo/po/zh_CN.po &&
	run_check 0 --report-typos=error --report-file-locations=warn &&
	expect_result "✅ Result: PASSED WITH WARNINGS" &&
	test_grep "^Files  *1 checked, 1 passed$" out &&
	test_grep ! "^Failures$" out &&
	test_grep ! "mismatched patterns" "$report"
'

test_expect_success "clean single file, quiet checks and verbose failure" '
	command=check-po input=po/zh_CN.po &&
	cat >headers <<-\EOF &&
	"PO-Revision-Date: 2021-03-04 22:41+0800\n"
	"Last-Translator: A U Thor <author@example.com>\n"
	"Language-Team: none\n"
	"MIME-Version: 1.0\n"
	EOF
	sed "2r headers" repo/po/zh_CN.po >clean &&
	mv clean repo/po/zh_CN.po &&
	run_check 0 --report-file-locations=none --report-typos=error &&
	expect_result "✅ Result: PASSED" &&
	test_grep ! "^Summary$" out &&
	run_check 0 --no-check-filter --report-typos=none &&
	make_user_friendly_and_stable_output <out >actual &&
	cat >expect <<-\EOF &&
	Translation statistics

	File Translated Fuzzy Untranslated
	po/zh_CN.po 1 0 0

	✅ Result: PASSED
	EOF
	test_cmp expect actual &&
	run_check 0 -v --no-check-filter --report-typos=none &&
	test_grep "Syntax check with msgfmt" out &&
	test_grep "^Translation statistics$" out &&
	input=po/fr.po &&
	run_check 1 -v --report-typos=error --report-file-locations=error &&
	expect_result "❌ Result: FAILED" &&
	test_grep "^Files  *1 checked, 1 failed$" out &&
	test_grep "^- po/fr.po: 1 filter issue, 1 pattern issue$" out &&
	for format in text markdown
	do
		for mode in -q -qq
		do
			run_check 1 --format="$format" "$mode" --report-typos=error --no-check-filter &&
			test_grep "mismatched patterns" out &&
			if test "$mode" = -q
			then
				test_grep "WARNING.*PO-Revision-Date" out
			else
				test_grep ! "PO-Revision-Date" out
			fi &&
			test_grep ! -E "Summary|Result:|Failures|Translation statistics" out &&
			run_check 2 --format="$format" "$mode" --no-check-filter missing.po &&
			test_grep "cannot access" err &&
			test_grep ! -E "Summary|Result:" out || return 1
		done
	done
'

test_expect_success "report shared template errors once and skip empty file counts" '
	test_expect_code 2 git -C repo po-helper --no-special-gettext-versions check-po \
		--pot-file=absent.pot --no-check-filter --report-typos=error po/fr.po po/zh_CN.po >out 2>err &&
	test_grep "absent.pot" err &&
	report=out &&
	expect_result "❌ Result: INCOMPLETE" &&
	test_grep "^Files  *2 checked, 2 incomplete$" out &&
	test_grep "^Execution errors  *1$" out &&
	test_grep "^- po/fr.po: 1 pattern issue, shared template unavailable$" out &&
	test_grep "^- po/zh_CN.po: shared template unavailable$" out &&
	test_grep "^- Invocation: 1 execution error (template, absent.pot)$" out &&
	command=check-po input=missing.po &&
	run_check 2 &&
	expect_result "❌ Result: INCOMPLETE" &&
	test_grep ! "^Files " out &&
	test_grep "^- Invocation: 1 execution error (input, missing.po)$" out &&
	run_check 2 --policy=invalid &&
	test_grep "unknown check-po policy" err &&
	test_must_be_empty out
'

test_expect_success "missing path cannot inject report lines or terminal controls" '
	command=check-po &&
	input=$(printf "missing\n✅ Result: PASSED\n::error::fake\n\033[31m.po") &&
	run_check 2 &&
	test_grep "cannot access" err &&
	test_grep -F "missing\n✅ Result: PASSED\n::error::fake\n" err &&
	test_grep ! "^::" err &&
	test_grep ! "$(printf "\033")" err &&
	test "$(grep -cE "^(✅|❌) Result:" out)" = 1 &&
	test "$(tail -1 out)" = "❌ Result: INCOMPLETE"
'

check_direct_visibility () {
	run_check "$1" --format="$format" $mode --report-file-locations=none $3 &&
	test_grep ! "$(printf "\033")" out &&
	test_grep "INFO.*location comment contains line number" out &&
	if test "$2" = none
	then
		test_grep ! "pattern check" out
	else
		test_grep "$2.*mismatched patterns" out
	fi &&
	case "$mode" in
	-q|-qq)
		test_grep ! -E "Summary|Result:|Failures|Translation statistics" out
		;;
	*)
		test_grep -E "^(### )?Translation statistics$" out &&
		case "$2" in
		ERROR) expect_result "❌ Result: FAILED" ;;
		WARNING) expect_result "✅ Result: PASSED WITH WARNINGS" ;;
		none) expect_result "✅ Result: PASSED" ;;
		esac
		;;
	esac
}

test_expect_success "text and Markdown visibility do not change local or Actions policy" '
	(
		command=check-po input=po/fr.po &&
		sed "2r headers" repo/po/fr.po >complete &&
		mv complete repo/po/fr.po &&
		unset GITHUB_EVENT_NAME &&
		export GITHUB_ACTIONS &&
		for GITHUB_ACTIONS in false true
		do
			for format in text markdown
			do
				for mode in "" -q -qq -v
				do
					if test "$GITHUB_ACTIONS" = true
					then
						check_direct_visibility 0 WARNING "" &&
						check_direct_visibility 1 ERROR --report-typos=error
					else
						check_direct_visibility 1 ERROR "" &&
						check_direct_visibility 0 WARNING --report-typos=warn
					fi &&
					check_direct_visibility 0 none --report-typos=none || exit 1
				done
			done
		done
	)
'

test_expect_success "directory checks keep first occurrence and omit empty sections" '
	command=check-po input=po &&
	mkdir "repo/other locale" &&
	cp repo/po/fr.po "repo/other locale/fr.po" &&
	run_check 1 --no-check-filter --report-typos=error "other locale/fr.po" po po/fr.po &&
	expect_result "❌ Result: FAILED" &&
	grep -E "^[0-9]+\. |\.po$|^- .*\.po:" out >actual &&
	cat >expect <<-\EOF &&
	1. File checks
	other locale/fr.po
	po/fr.po
	2. Translation statistics
	3. Summary
	- other locale/fr.po: 1 pattern issue
	- po/fr.po: 1 pattern issue
	EOF
	test_cmp expect actual &&
	test_grep "^Files  *3 checked, 1 passed, 2 failed$" out &&
	test_grep "^Total  *3  *0  *0$" out &&
	run_check 2 --report-file-locations=none --report-typos=error "other locale/fr.po" po &&
	expect_result "❌ Result: INCOMPLETE" &&
	test_grep "^Files  *3 checked, 1 passed, 1 failed, 1 incomplete$" out &&
	test_grep "^- other locale/fr.po: 1 pattern issue, 1 execution error (index)$" out &&
	test_grep "^- po/fr.po: 1 pattern issue$" out &&
	run_check 0 --no-check-filter --report-typos=none po/fr.po &&
	expect_result "✅ Result: PASSED" &&
	grep -E "^[0-9]+\. " out >actual &&
	printf "1. Translation statistics\n2. Summary\n" >expect &&
	test_cmp expect actual &&
	test_grep "^Files  *2 checked, 2 passed$" out
'

test_expect_success "fixed POT reports match for both Git policies and respect generic" '
	command=check-po input=po/fr.po report_pot=git.pot &&
	test_when_finished "unset report_pot" &&
	sed "s/^msgstr .*/msgstr \"\"/" repo/po/zh_CN.po >repo/git.pot &&
	run_check 1 --report-typos=error --no-check-filter &&
	expect_result "❌ Result: FAILED" &&
	test_grep "^po/fr.po  *1  *0  *0  *0  *0$" out &&
	mv out default &&
	run_check 1 --report-typos=error --no-check-filter --policy=git-l10n &&
	test_cmp default out &&
	input="other locale/fr.po" &&
	sed "s/Project-Id-Version: Git/Project-Id-Version: Example/" repo/po/fr.po >"repo/$input" &&
	run_check 0 --policy=generic --report-typos=error --no-check-filter &&
	expect_result "✅ Result: PASSED" &&
	test_grep ! "pattern check" out &&
	test_grep "^other locale/fr.po  *1  *0  *0  *0  *0$" out
'

test_expect_success "default text and Markdown agree on failed files and template counts" '
	command=check-po input=po report_pot=git.pot &&
	test_when_finished "unset report_pot" &&
	run_check 1 --no-check-filter --report-typos=error &&
	expect_result "❌ Result: FAILED" &&
	test_grep "^Total  *2  *0  *0  *0  *0$" out &&
	test_grep "^Files  *2 checked, 1 passed, 1 failed$" out &&
	test_grep "^Pattern checks  *1 error$" out &&
	mv out default &&
	run_check 1 --format=text --no-check-filter --report-typos=error &&
	test_cmp default out &&
	run_check 1 --format=markdown --no-check-filter --report-typos=error &&
	expect_result "❌ Result: FAILED" &&
	test_grep ! "$(printf "\033")" out &&
	test_grep -F "\`[po/fr.po:13]\`" out &&
	grep -E "^### |^\`[^\`]|^\| [^ -]|^\*\*Failures|^- \`" out | sed "s/  */ /g" >actual &&
	cat >expect <<-\EOF &&
	### 1. File checks
	`po/fr.po`
	### 2. Translation statistics
	| File | Translated | Fuzzy | Untranslated | Missing | Extra |
	| `po/fr.po` | 1 | 0 | 0 | 0 | 0 |
	| `po/zh_CN.po` | 1 | 0 | 0 | 0 | 0 |
	| Total | 2 | 0 | 0 | 0 | 0 |
	### 3. Summary
	| Check | Result |
	| Files | 2 checked, 1 passed, 1 failed |
	| Syntax | 2 passed |
	| Errors | 1 |
	| Pattern checks | 1 error |
	**Failures**
	- `po/fr.po`: 1 pattern issue
	EOF
	test_cmp expect actual
'

test_expect_success "single-file Markdown reports preserve all success and execution states" '
	command=check-po input=po/fr.po &&
	run_check 0 --format=markdown --no-check-filter --report-typos=none &&
	expect_result "✅ Result: PASSED" &&
	test_grep "^### Translation statistics$" out &&
	test_grep ! "Summary" out &&
	run_check 0 --format=markdown --no-check-filter --report-typos=warn &&
	expect_result "✅ Result: PASSED WITH WARNINGS" &&
	test_grep "^### Summary$" out &&
	test_grep "^| Pattern checks  *| 1 warning  *|$" out &&
	input=missing.po &&
	run_check 2 --format=markdown &&
	expect_result "❌ Result: INCOMPLETE" &&
	test_grep ! "Translation statistics" out &&
	test_grep -F "Invocation: 1 execution error (input, \`missing.po\`)" out
'

test_expect_success "invalid report format fails before accessing the input" '
	command=check-po input=missing.po &&
	run_check 2 --format=md &&
	test_grep "text or markdown" err &&
	test_must_be_empty out
'

test_expect_success "help shows how to save each report on stdout" '
	git po-helper check-po --help >help &&
	test_grep -F "check-po --format=markdown --pot-file=no po/ >report.md" help &&
	test_grep -F "INCOMPLETE exits 2" help &&
	git po-helper check-commits --help >help &&
	test_grep -F "check-commits --format=markdown main..HEAD >report.md" help &&
	test_grep -F "revision followed by the msgid line" help
'

test_expect_success "check-po reports stdout write failures on stderr" '
	for format in text markdown
	do
		test_expect_code 2 git -C repo po-helper check-po --format="$format" \
			--no-check-filter --pot-file=no po/zh_CN.po 1</dev/null 2>err &&
		test_grep "cannot write report to stdout" err &&
		test_grep ! "Result:" err || return 1
	done
'

test_done
