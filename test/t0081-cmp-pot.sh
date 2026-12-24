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
	test_must_fail git -C workdir $HELPER check-po --report-typos=error --pot-file=use_if_exist \
		--report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	expect_typo_report "$TEST_DIRECTORY/t0081-zh_CN.expect" >expect &&
	test_cmp expect actual
'

test_expect_success "ko.po: has untranslated strings" '
	test_must_fail git -C workdir $HELPER check-po --report-typos=error --pot-file=use_if_exist \
		--report-file-locations=none po/ko.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	expect_typo_report "$TEST_DIRECTORY/t0081-ko.expect" >expect &&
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
		"Language: en\\n"
		"Content-Transfer-Encoding: 8bit\\n"
		"Content-Type: text/plain; charset=UTF-8\\n"

		msgid "$dir"
		msgstr "$dir"
		EOF
		sed "/Language:/d;/Content-Transfer-Encoding:/d" "$dir/en.po" >"$dir/git.pot" || return 1
	done &&
	check="git $HELPER check-po --no-check-filter --pot-file=use_if_exist" &&
	$check A/en.po B/en.po &&
	$check B/en.po A/en.po &&
	mv B/git.pot saved.pot &&
	$check A/en.po B/en.po >out 2>&1 &&
	test_grep "WARNING.*B/en.po.*No POT file found" out &&
	test_grep ! "WARNING.*A/en.po.*No POT file found" out &&
	echo invalid >B/git.pot &&
	test_expect_code 2 $check A/en.po B/en.po &&
	test_expect_code 2 $check B/en.po A/en.po &&
	mv saved.pot B/git.pot &&
	$check A/en.po B/en.po &&
	cp A/en.po B/en.po &&
	git $HELPER check-po --no-check-filter --pot-file=A/git.pot A/en.po B/en.po
'

test_expect_success "missing translation advice respects project default" '
	echo "projects: {Git: {default_action: use_if_exist}}" >project.yaml &&
	test_expect_code 1 git $HELPER --config project.yaml check-po --no-check-filter B/en.po >out &&
	test_grep "git-po-helper update .*B/en.po" out &&
	test_grep ! "git-po-helper .*--pot-file" out
'

test_expect_success "required template failures skip both comparisons" '
	check="git $HELPER check-po --no-check-filter" &&
	for mode in "" -q -qq -v
	do
		test_expect_code 2 $check $mode --pot-file=missing.pot A/en.po >out 2>err &&
		test_grep ! "Translation comparison" out &&
		test_grep "Translation comparison" err &&
		test_grep "ERROR.*A/en.po.*missing.pot does not exist" err &&
		test_grep ! "Incomplete translations found" out &&
		case "$mode" in
		-q*) test_grep ! "Skipping translation" out ;;
		*) test "$(grep -c "Skipping translation" out)" = 1 ;;
		esac || return 1
	done &&
	echo invalid >required.pot &&
	test_expect_code 2 $check --pot-file=required.pot A/en.po >out 2>err &&
	test_grep "invalid POT required.pot" err &&
	test_grep "Skipping translation completeness and entry order checks" out &&
	test_grep ! "Incomplete translations found" out &&
	for mode in "" -q -qq -v
	do
		test_expect_code 2 $check $mode --pot-file=build A/en.po >out 2>err &&
		test "$(grep -c "fail to build pot file" err)" = 1 &&
		test_grep "ERROR.*fail to build pot file" err &&
		test_grep ! "Incomplete translations found" out &&
		case "$mode" in
		-q*) test_grep ! "Try --pot-file=download" out &&
			test_grep ! "Skipping translation" out ;;
		*) test_grep "INFO.*Try --pot-file=download" out &&
			test_grep "Skipping translation" out ;;
		esac || return 1
	done &&
	cp B/git.pot required.pot &&
	test_expect_code 1 $check --pot-file=required.pot A/en.po >out 2>err &&
	test_grep "Incomplete translations found" out &&
	test_grep ! "Skipping translation" out &&
	cp A/git.pot required.pot &&
	$check --pot-file=required.pot A/en.po
'

test_expect_success "optional template absence only warns when enabled" '
	mkdir optional &&
	cp A/en.po optional/en.po &&
	check="git $HELPER check-po --no-check-filter" &&
	for mode in "" -q -qq -v
	do
		$check $mode --pot-file=use_if_exist optional/en.po >out 2>err &&
		test_must_be_empty err &&
		case "$mode" in
		-qq)
			test_grep ! "Translation comparison" out &&
			test_grep ! "No POT file found" out ;;
		*)
			test_grep "Translation comparison" out &&
			test_grep "WARNING.*optional/en.po.*No POT file found for project Git" out ;;
		esac &&
		case "$mode" in
		-q*) test_grep ! "Skipping translation" out ;;
		*) test "$(grep -c "Skipping translation completeness and entry order checks" out)" = 1 ;;
		esac || return 1
	done &&
	test_expect_code 2 $check --pot-file=optional/git.pot optional/en.po 2>err &&
	test_grep "does not exist" err &&
	$check --pot-file=no optional/en.po >out &&
	test_grep ! "Translation comparison" out &&
	test_grep ! "Skipping translation" out &&
	cp optional/en.po optional/invalid_locale.po &&
	test_expect_code 1 $check --pot-file=use_if_exist optional/invalid_locale.po >out &&
	test_grep "No POT file found" out
'

test_expect_success SYMLINKS "optional template access errors fail until recovery" '
	check="git $HELPER check-po --no-check-filter --pot-file=use_if_exist" &&
	ln -s git.pot optional/git.pot &&
	test_expect_code 2 $check optional/en.po >out 2>err &&
	test_grep "ERROR.*stat .*optional/git.pot" err &&
	test_grep ! "No POT file found" err &&
	test_grep "Skipping translation" out &&
	rm optional/git.pot &&
	mkdir optional/git.pot &&
	test_expect_code 2 $check optional/en.po 2>err &&
	test_grep "not a regular file" err &&
	rmdir optional/git.pot &&
	echo invalid >optional/git.pot &&
	test_expect_code 2 $check optional/en.po 2>err &&
	test_grep "failed to parse POT" err &&
	cp optional/en.po optional/git.pot &&
	$check optional/en.po >out 2>err &&
	test_grep ! "Skipping translation" out
'

test_expect_success "malformed PO keeps explicit template errors and checks later files" '
	check="git $HELPER check-po --no-check-filter" &&
	mkdir dir.pot &&
	>empty.pot &&
	echo invalid >broken.pot &&
	sed -e "s/Language: en/Language: de/" -e "s/^msgstr \"A\"/msgstr \"A/" A/en.po >de.po &&
	for pot in missing.pot dir.pot empty.pot broken.pot
	do
		test_expect_code 2 $check --pot-file="$pot" de.po >out 2>err &&
		test_grep "Syntax check with msgfmt" out &&
		test_grep "ERROR.*de.po.*$pot" err &&
		test 1 = "$(grep -c "Skipping translation completeness" out)" &&
		test 1 = "$(grep -c "Skipping checks that require a valid PO" out)" &&
		test_grep ! "Incomplete translations found" out || return 1
	done &&
	test_expect_code 1 $check --pot-file=no de.po &&
	test_expect_code 1 $check -v --pot-file=A/git.pot de.po A/en.po >out &&
	test_grep "INFO.*en.po.*translated message" out &&
	sed "s/Language: en/Language: de/" A/en.po >de.po &&
	$check --pot-file=A/git.pot de.po
'

test_expect_success "adjacent PO literals preserve keys and escape boundaries" '
	sed -e "s/Language: en/Language: de/" -e "s/^msgid \"A\"/msgid \"Hi there\"/" A/en.po >de.po &&
	sed -e "s/Language: de/Language: fr/" -e "s/Hi there/Hi\\\" \\\" there/" de.po >fr.po &&
	test_grep "Hi.*\" \" there" fr.po &&
	for po in de.po fr.po
	do
		cp "$po" keys.pot &&
		git $HELPER check-po --no-check-filter --pot-file=keys.pot de.po fr.po || return 1
	done &&
	printf "%s\n" "msgid \"\\1\" \"2\"" "msgstr \"ok\"" >split.po &&
	printf "%s\n" "msgid \"\\0012\"" "msgstr \"ok\"" >joined.po &&
	printf "%s\n" "msgid \"\\12\"" "msgstr \"ok\"" >different.po &&
	git $HELPER msg-cat -o cat.po split.po &&
	git $HELPER msg-select -o selected.po cat.po &&
	git $HELPER compare --assert-no-changes joined.po selected.po &&
	git $HELPER compare --assert-changes different.po selected.po &&
	cat >literal.po <<-\EOF &&
	msgid "x" "\\" "n" "z"
	msgstr "ok"
	EOF
	git $HELPER msg-cat -o cat.po literal.po &&
	git $HELPER msg-select -o selected.po cat.po &&
	git $HELPER compare --assert-no-changes literal.po selected.po
'

test_done
