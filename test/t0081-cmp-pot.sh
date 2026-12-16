#!/bin/sh

test_description="compare po/git.pot"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	(
		cd workdir &&
		git checkout master &&
		test -f po/git.pot
	)
'

test_expect_success "zh_CN.po: all translated" '
	test_must_fail git -C workdir $HELPER check-po --report-typos=error --pot-file=po/git.pot \
		--report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	cp "$TEST_DIRECTORY/t0081-zh_CN.expect" expect &&
	test_cmp expect actual
'

test_expect_success "ko.po: has untranslated strings" '
	test_must_fail git -C workdir $HELPER check-po --report-typos=error --pot-file=po/git.pot \
		--report-file-locations=none po/ko.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	cp "$TEST_DIRECTORY/t0081-ko.expect" expect &&
	test_cmp expect actual
'

test_expect_success "same project in two directories uses independent templates" '
	for dir in A B
	do
		mkdir "$dir" &&
		cat >"$dir/en.po" <<-EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\\n"
		"Content-Type: text/plain; charset=UTF-8\\n"

		msgid "$dir"
		msgstr "$dir"
		EOF
		cp "$dir/en.po" "$dir/git.pot" || return 1
	done &&
	check="git $HELPER check-po --no-check-filter --pot-file=use_if_exist" &&
	$check A/en.po B/en.po &&
	$check B/en.po A/en.po &&
	mv B/git.pot saved.pot &&
	$check A/en.po B/en.po >out 2>&1 &&
	test_grep "WARNING.*B/en.po" out &&
	test_grep ! "WARNING.*A/en.po" out &&
	echo invalid >B/git.pot &&
	test_expect_code 2 $check A/en.po B/en.po &&
	test_expect_code 2 $check B/en.po A/en.po &&
	mv saved.pot B/git.pot &&
	$check A/en.po B/en.po &&
	cp A/en.po B/en.po &&
	git $HELPER check-po --no-check-filter --pot-file=A/git.pot A/en.po B/en.po
'

test_done
