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
		"$command" --pot-file=no "$@" "$input" >out 2>err &&
	case "$command" in
	check-commits) test_must_be_empty err && report=out ;;
	check-po) test_must_be_empty out && report=err ;;
	esac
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
		test_grep "ERROR .*No stage-0 index entry" "$report" &&
		test_grep "ERROR .*mismatched patterns" "$report" || return 1
	done &&
	run_check 2 --report-typos=error --report-file-locations=warn po/fr.po &&
	test_grep "WARNING .*location comment contains line number" "$report" &&
	test_grep "ERROR .*No stage-0 index entry" "$report" &&
	test_grep "ERROR .*mismatched patterns" "$report"
'

test_expect_success "repair the index and translation independently" '
	command=check-po input=po/zh_CN.po &&
	run_check 2 --report-typos=error --report-file-locations=warn &&
	git -C repo add po/zh_CN.po &&
	run_check 1 --report-typos=error --report-file-locations=warn &&
	test_grep ! "No stage-0 index entry" "$report" &&
	test_grep "ERROR .*mismatched patterns" "$report" &&
	sed "s/命令的退出码res/\$command 的退出码 \$res/" repo/po/zh_CN.po >fixed &&
	mv fixed repo/po/zh_CN.po &&
	run_check 0 --report-typos=error --report-file-locations=warn &&
	test_grep ! "mismatched patterns" "$report"
'

test_done
