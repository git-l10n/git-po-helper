#!/bin/sh

test_description="test git-po-helper update"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_FILE="--pot-file=use_if_exist"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	(
		cd workdir &&
		git checkout po-2.31.1 &&
		test -f po/git.pot
	)
'

test_expect_success "missing final newline in a plural translation exits 1" '
	cat >workdir/en.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: en\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Plural-Forms: nplurals=2; plural=(n != 1);\n"

	msgid "one\n"
	msgid_plural "many\n"
	msgstr[0] "one\n"
	msgstr[1] "many"
	EOF
	test_expect_code 1 git -C workdir $HELPER check-po --no-check-filter --pot-file=no en.po >out 2>&1 &&
	test_grep "Syntax check with msgfmt" out &&
	test_grep "WARNING.*PO-Revision-Date.*msgfmt" out &&
	test_grep ! "ERROR.*PO-Revision-Date" out &&
	test "$(grep -c "PO header" out)" = 1 &&
	test "$(grep -c "PO-Revision-Date" out)" = 1
'

test_expect_success "directory paths and core positions refer to the original PO" '
	mkdir -p paths/po "paths/other locale" paths/tmp &&
	cp workdir/en.po paths/po/en.po &&
	cp workdir/en.po "paths/other locale/en.po" &&
	(
		cd paths &&
		echo "po/git-core.pot:" >Makefile &&
		cat >po/git-core.pot <<-\EOF &&
		msgid "added"
		msgstr ""

		msgid "one\n"
		msgid_plural "many\n"
		msgstr[0] ""
		msgstr[1] ""
		EOF
		TMPDIR="$PWD/tmp" &&
		export TMPDIR &&
		test_expect_code 1 git $HELPER check-po --no-check-filter --pot-file=no --core po "other locale/en.po" >out 2>err &&
		test_must_be_empty err &&
		for path in "po/en.po" "other locale/en.po"
		do
			test_grep -F "[$path:9]  msgstr[1]" out &&
			test_grep -F "[$path:12] (core)" out &&
			test_cmp ../workdir/en.po "$path" || return 1
		done &&
		test_grep ! "tmp-core-po" out &&
		test_expect_code 1 git $HELPER check-po --format=markdown --no-check-filter --pot-file=no --core po/en.po >out 2>err &&
		test_must_be_empty err &&
		test_grep -F "\`[po/en.po:12]\` (core)" out &&
		mkdir bin &&
		write_script bin/msgmerge <<-\EOF &&
		# A new entry with the same broken translation has no original line.
		sed "s/^msgid \"one/msgid \"new/" po/en.po >"$4"
		EOF
		PATH="$PWD/bin:$PATH" &&
		export PATH &&
		test_expect_code 1 git $HELPER check-po --no-check-filter --pot-file=no --core po/en.po >out 2>err &&
		test_must_be_empty err &&
		test_grep -F "[po/en.po] (core)  msgstr[1]" out &&
		test_grep ! -E "\[po/en.po:[0-9]+\] \(core\).*msgstr|tmp-core-po" out &&
		test_expect_code 1 git $HELPER check-po --format=markdown --no-check-filter --pot-file=no --core po/en.po >out 2>err &&
		test_must_be_empty err &&
		test_grep -F "\`[po/en.po]\` (core) \`msgstr[1]\`" out &&
		test_cmp ../workdir/en.po po/en.po &&
		test_dir_is_empty tmp
	)
'

test_expect_success "template differences and core coverage survive failed checks and retries" '
	mkdir -p coverage/po coverage/tmp coverage/bin &&
	(
		cd coverage &&
		TMPDIR="$PWD/tmp" &&
		export TMPDIR &&
		sed "/^msgid \"one/,\$d" ../workdir/en.po >original &&
		cat >>original <<-\EOF &&
		msgid "A"
		msgstr "a"

		#, fuzzy
		msgid "B"
		msgstr "b"

		msgid "C"
		msgstr ""

		msgid "E"
		msgstr "e"
		EOF
		cp original en.po &&
		cat >po/git-core.pot <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "A"
		msgstr ""

		msgid "B"
		msgstr ""

		msgid "C"
		msgstr ""

		msgid "D"
		msgstr ""
		EOF
		check="git $HELPER check-po --no-check-filter" &&
		for policy in auto git-l10n generic
		do
			test_expect_code 1 $check --policy=$policy --pot-file=po/git-core.pot en.po >out 2>err &&
			test_must_be_empty err &&
			test_grep -F "[po/git-core.pot:15] D" out &&
			test_grep -F "[en.po:13] B" out &&
			test_grep -F "[en.po:16] C" out &&
			test_grep -F "[en.po:19] E" out &&
			test_grep "^en.po  *2  *1  *1  *1  *1$" out || return 1
		done &&
		check="$check --core --pot-file=no en.po" &&
		printf ".PHONY: po/git-core.pot\npo/git-core.pot:\n\tfalse\n" >Makefile &&
		test_expect_code 2 $check >out 2>err &&
		test_grep "Result: INCOMPLETE" out &&
		test_grep "fail to create" err &&
		test_grep "^en.po  *?  *?  *?  *?  *?$" out &&
		test_cmp original en.po &&
		test_dir_is_empty tmp &&
		echo "po/git-core.pot:" >Makefile &&
		write_script bin/msgmerge <<-\EOF &&
		exit 1
		EOF
		(
			PATH="$PWD/bin:$PATH" &&
			export PATH &&
			test_expect_code 2 $check >out 2>err
		) &&
		test_grep "Result: INCOMPLETE" out &&
		test_grep "fail to update core" err &&
		test_grep "^en.po  *4  *1  *1  *1  *1$" out &&
		test_cmp original en.po &&
		test_dir_is_empty tmp &&
		$check >out 2>err &&
		test_must_be_empty err &&
		test_grep "^Core translations$" out &&
		test_grep ! "Extra" out &&
		test_grep "^en.po  *2  *1  *1$" out &&
		test_grep "^en.po  *4  *1  *1  *1  *1$" out &&
		$check --format=markdown >out 2>err &&
		test_must_be_empty err &&
		test_grep -F "**Core translations**" out &&
		test_grep ! "Extra" out &&
		sed "s/  */ /g" out >actual &&
		test_grep -F "| \`en.po\` | 4 | 1 | 1 | 1 | 1 |" actual &&
		test_cmp original en.po &&
		test_dir_is_empty tmp
	)
'

test_expect_success "bad syntax of zh_CN.po" '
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

	#: remote.c:399
	msgid "more than one receivepack given, using the first"
	msgstr "提供了一个以上的 receivepack，使用第一个"

	#: remote.c:407
	msgid "more than one uploadpack given, using the first"
	msgstr "提供了一个以上的 uploadpack，使用第一个"

	msgid "po-helper test: not a real l10n message: xyz"
	msgstr "po-helper 测试：不是一个真正的本地化字符串: xyz""
	EOF

	test_expect_code 1 git -C workdir $HELPER check-po $POT_FILE --report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp "$TEST_DIRECTORY/t0030-bad-syntax.expect" actual
'

test_expect_success "after fixing syntax, report missing and obsolete translations" '
	sed "\$s/\"\"$/\"/" workdir/po/zh_CN.po >fixed &&
	mv fixed workdir/po/zh_CN.po &&
	test_expect_code 1 git -C workdir $HELPER check-po $POT_FILE --report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp "$TEST_DIRECTORY/t0030-incomplete.expect" actual
'

test_expect_success "update zh_CN successfully" '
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

	#: remote.c:399
	msgid "more than one receivepack given, using the first"
	msgstr "提供了一个以上的 receivepack，使用第一个"

	#: remote.c:407
	msgid "more than one uploadpack given, using the first"
	msgstr "提供了一个以上的 uploadpack，使用第一个"
	EOF

	git -C workdir $HELPER update --pot-file=po/git.pot po/zh_CN.po
'

test_expect_success "check update of zh_CN.po" '
	git -C workdir $HELPER check-po $POT_FILE --report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	cp "$TEST_DIRECTORY/t0030-check-update.expect" expect &&
	test_cmp expect actual
'

test_expect_success "check core update of zh_CN.po" '
	git -C workdir $HELPER check-po $POT_FILE --report-file-locations=none --core po/zh_CN.po po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	cp "$TEST_DIRECTORY/t0030-check-core.expect" expect &&
	test_cmp expect actual
'

test_expect_success "offline Git policy requires one explicit POT and PO inputs" '
	mkdir offline &&
	(
		cd offline &&
		cat >fr.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: git French Localization Project\n"
		"Language: fr\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "hello"
		msgstr "bonjour"
		EOF
		sed "/Language:/d;/Content-Transfer-Encoding:/d" fr.po >git.pot &&
		sed "s/Language: fr/Language: de/" fr.po >de.po &&
		opts="check-po --policy=git-l10n --no-check-filter" &&
		git-po-helper $opts -v --pot-file=git.pot . >out 2>&1 &&
		test $(grep -c "SHA-256 " out) -eq 2 &&
		test_grep ! "downloading" out &&
		test_expect_code 2 git-po-helper $opts fr.po &&
		for option in auto download build make update no false use_if_exist missing.pot ./
		do
			test_expect_code 2 git-po-helper $opts --pot-file="$option" fr.po || exit 1
		done &&
		test_expect_code 2 git-po-helper $opts --core --pot-file=git.pot fr.po &&
		test_expect_code 2 git-po-helper $opts --pot-file=git.pot fr.po git.pot &&
		test_expect_code 2 git-po-helper check-po --policy=unknown fr.po &&
		echo "{}" >invalid.pot &&
		test_expect_code 2 git-po-helper $opts --pot-file=invalid.pot fr.po &&
		sed "s/Language: fr/Language: es/;s/Version: git/Version: Other/" fr.po >es.po &&
		test_expect_code 1 git-po-helper $opts --pot-file=git.pot es.po fr.po >out 2>&1 &&
		test_grep "expected Git in Project-Id-Version" out &&
		test_grep "^fr\.po$" out &&
		test_grep "^Syntax .*2 passed$" out &&
		test_expect_code 1 git-po-helper check-po --no-check-filter --pot-file=git.pot es.po fr.po >default 2>&1 &&
		test_cmp out default &&
		test_expect_code 2 git-po-helper $opts --pot-file=missing.pot es.po >out 2>&1 &&
		test_grep "expected Git in Project-Id-Version" out &&
		test_grep "missing.pot" out &&
		git-po-helper check-po --policy=generic --no-check-filter es.po &&
		test_expect_code 2 git-po-helper check-po --policy= fr.po &&
		sed "s/bonjour/\\\\351/" fr.po >it.po &&
		printf "# \351\n" >>it.po &&
		test_expect_code 1 git-po-helper check-po --no-go-format-check --no-check-filter --pot-file=no it.po >out 2>&1 &&
		test_grep "encoding.raw" out &&
		test_grep "encoding.translation" out &&
		test_grep "header.locale-mismatch" out &&
		cat >>es.po <<-\EOF &&

		msgid "exit code $res from $command is < 0 or >= 128"
		msgstr "code de sortie"
		EOF
		test_expect_code 1 git-po-helper $opts --report-typos=warn --pot-file=git.pot es.po >out 2>&1 &&
		test_grep "msgid/msgstr pattern check" out &&
		test_grep "expected Git in Project-Id-Version" out &&
		test_grep "obsolete string(s)" out &&
		cp git.pot "more strings.pot" &&
		printf "\nmsgid \"extra\"\nmsgstr \"\"\n" >>"more strings.pot" &&
		test_expect_code 1 git-po-helper $opts --pot-file="more strings.pot" fr.po >out 2>&1 &&
		test_grep "git-po-helper check-po --policy=git-l10n --pot-file=.*more strings.pot.*fr.po" out &&
		test_grep "git-po-helper update --pot-file=.*more strings.pot.*fr.po" out
	)
'

test_expect_success "default checks use Git literals and git.pot despite a Gitk declaration" '
	mkdir local-policy &&
	(
		cd local-policy &&
		sed "s/Version: Other/Version: Gitk/" ../offline/es.po >gitk.pot &&
		cp gitk.pot es.po &&
		cp "../offline/more strings.pot" git.pot &&
		opts="check-po --no-check-filter --report-typos=warn --pot-file=use_if_exist" &&
		test_expect_code 1 git-po-helper $opts es.po >out 2>&1 &&
		test_grep "expected Git in Project-Id-Version" out &&
		test_grep "msgid/msgstr pattern check" out &&
		test_grep "new string(s) in POT" out &&
		git-po-helper $opts --policy=generic es.po
	)
'

test_expect_success "native PO rejection, valid alternate spelling and broken Git POT" '
	(
		cd offline &&
		opts="check-po --no-check-filter" &&
		sed "s/Language: fr/Language: it/;s/msgstr \"bonjour\"/msgstr\"bonjour\"/" fr.po >it.po &&
		msgfmt --check -o /dev/null it.po &&
		git-po-helper $opts --policy=git-l10n --pot-file=git.pot it.po &&
		sed "s/Language: fr/Language: it/;/^msgid \"hello\"/,\$d" fr.po >it.po &&
		cat >>it.po <<-\EOF &&
		#, c-format
		msgid "hello %s"
		msgstr "bonjour %Q"
		EOF
		test_expect_code 1 git-po-helper $opts --pot-file=no it.po &&
		test_expect_code 1 git-po-helper $opts --policy=git-l10n --pot-file=git.pot it.po &&
		cat >broken.pot <<-\EOF &&
		msgid "hello"
		#~ msgstr ""
		EOF
		test_expect_code 2 git-po-helper $opts --policy=git-l10n --pot-file=broken.pot it.po >out 2>&1 &&
		test_grep "invalid POT.*msgfmt" out
	)
'

test_expect_success "offline Git policy compares format declarations and merges parameter evidence" '
	mkdir formats &&
	(
		cd formats &&
		opts="check-po --policy=git-l10n --no-check-filter" &&
		cat >git.pot <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		#, c-format
		msgid "hello %s"
		msgstr ""
		EOF
		sed "s/Content-Type:/Language: fr\\\\nContent-Transfer-Encoding: 8bit\\\\nContent-Type:/;/^#,/d;\$s/msgstr \"\"/msgstr \"bonjour %s\"/" git.pot >fr.po &&
		test_expect_code 1 git-po-helper $opts --pot-file=git.pot fr.po >out 2>&1 &&
		test_grep "c-format: flag mismatch" out &&
		test_grep ! "argument 1 expects" out &&
		test_expect_code 1 git-po-helper check-po --no-check-filter --pot-file=git.pot fr.po >default 2>&1 &&
		test_cmp out default &&
		git-po-helper $opts -v --no-go-format-check --pot-file=git.pot fr.po >out 2>&1 &&
		test_grep "SHA-256" out &&
		test_grep ! "flag mismatch" out &&
		sed "s/Language: fr/Language: de/;s/bonjour %s/bonjour %d/" fr.po >de.po &&
		test_expect_code 1 git-po-helper $opts --pot-file=git.pot de.po >out 2>&1 &&
		test_grep "c-format: flag mismatch" out &&
		test_grep "c-format: argument 1 expects %s, got %d" out &&
		test $(grep -c "PO format compatibility" out) -eq 1 &&
		sed "s/Content-Type:/Language: it\\\\nContent-Transfer-Encoding: 8bit\\\\nContent-Type:/;\$s/msgstr \"\"/msgstr \"bonjour %d\"/" git.pot >it.po &&
		test_expect_code 1 git-po-helper $opts --pot-file=git.pot it.po >out 2>&1 &&
		test $(grep -c "c-format: argument 1 expects %s, got %d" out) -eq 1 &&
		test_grep "Go, msgfmt, POT" out &&
		test_grep ! "Targets:" out &&
		test_expect_code 1 git-po-helper $opts -v --pot-file=git.pot it.po >out 2>&1 &&
		test_grep "Rule: format.argument-mismatch" out &&
		test_grep "Sources: Go, msgfmt, POT" out &&
		test_grep "msgfmt: .*format specifications" out &&
		sed "s/Language: it/Language: es/;s/c-format/c-format, no-c-format/;s/bonjour %d/bonjour %s/" it.po >es.po &&
		for policy in "--pot-file=no" "--policy=git-l10n --pot-file=git.pot"
		do
			test_expect_code 1 git-po-helper check-po --no-check-filter $policy es.po >out 2>&1 &&
			test $(grep -c "conflicting flags: c-format, no-c-format" out) -eq 1 || exit 1
		done
	)
'

test_expect_success "offline Git snapshot validation and coverage survive the format switch" '
	(
		cd formats &&
		opts="check-po --policy=git-l10n --no-check-filter" &&
		sed "s/c-format/c-format, no-c-format/" git.pot >bad.pot &&
		cat >>git.pot <<-\EOF &&

		msgid "next"
		msgstr ""

		msgid "missing"
		msgstr ""
		EOF
		sed "s/Language: fr/Language: pt/;/^msgid .*hello/,\$d" fr.po >pt.po &&
		cat >>pt.po <<-\EOF &&
		msgid "next"
		msgstr "suite"

		msgid "hello %s"
		msgstr "bonjour %s"
		EOF
		for mode in --no-go-format-check=false --no-go-format-check
		do
			test_expect_code 2 git-po-helper $opts $mode fr.po &&
			test_expect_code 2 git-po-helper $opts $mode --pot-file=bad.pot fr.po >out 2>&1 &&
			test_grep "invalid POT" out &&
			test_expect_code 1 git-po-helper $opts -v $mode --pot-file=git.pot pt.po >out 2>&1 &&
			test_grep "SHA-256" out &&
			test_grep "Incomplete translations" out &&
			test_grep "out of order" out || exit 1
		done
	)
'

test_expect_success "Git requires exact header names and merges native missing fields" '
	mkdir -p fields/po fields/Documentation/config &&
	(
		cd fields &&
		echo "core.oldName::" >Documentation/config/core.txt &&
		cat >valid <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: fr\n"
		"Content-Type: text/plain; charset=UTF-8\n"
		"Content-Transfer-Encoding: 8bit\n"

		msgid "hello"
		msgstr "bonjour"
		EOF
		opts="check-po --no-check-filter --pot-file=no" &&
		tab=$(printf "\t") &&
		for pair in Project-Id-Version:project Language:language Content-Type:mime Content-Transfer-Encoding:transfer
		do
			key=${pair%:*} &&
			rule=${pair#*:} &&
			for name in "$key " " $key" "$key$tab"
			do
				sed "s/$key:/$name:/" valid >fr.po &&
				test_expect_code 1 git-po-helper $opts fr.po >out 2>&1 &&
				test_grep "ERROR.*\[fr.po:2\].*header\.$rule missing $key.*\[msgfmt, Git\]" out &&
				test $(grep -Ec "$key([^A-Za-z-]|$)" out) -eq 1 || exit 1
			done || exit 1
		done &&
		sed "s/Version:/Version :/" valid >fr.po &&
		test_expect_code 1 git-po-helper $opts --policy=generic fr.po >out 2>&1 &&
		test_grep "project name is not defined in PO file" out &&
		sed "/Language:/d;/Content-Transfer-Encoding:/d;s/bonjour//" valid >po/git.pot &&
		git-po-helper $opts po/git.pot >out 2>err &&
		test_must_be_empty err &&
		test_grep ! "Translation statistics" out &&
		test_grep "^✅ Result: PASSED" out &&
		sed "s/Version:/Version :/" po/git.pot >po/bad.pot &&
		test_expect_code 1 git-po-helper $opts po/bad.pot >out 2>&1 &&
		test_grep "ERROR.*\[po/bad.pot:2\].*header\.project missing Project-Id-Version \[Git\]" out &&
		test $(grep -c "header.project" out) -eq 1
	)
'

test_expect_success "report plural errors once in the PO header with and without Go" '
	mkdir plurals &&
	(
		cd plurals &&
		cat >valid <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"PO-Revision-Date: 2026-01-01 12:00+0000\n"
		"Last-Translator: A <a@example.org>\n"
		"Language-Team: French <fr@example.org>\n"
		"MIME-Version: 1.0\n"
		"Language: fr\n"
		"Content-Type: text/plain; charset=UTF-8\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Plural-Forms: nplurals=2; plural=(n > 1);\n"

		msgid "one"
		msgid_plural "many"
		msgstr[0] "un"
		msgstr[1] "plusieurs"
		EOF
		opts="check-po --no-check-filter --pot-file=no" &&
		cp valid fr.po &&
		git-po-helper $opts fr.po &&
		for expr in bogus "(n / 0)"
		do
			sed "s|(n > 1)|$expr|" valid >fr.po &&
			test_expect_code 1 git-po-helper $opts fr.po >out 2>&1 &&
			test_grep "ERROR.*\[fr.po:1\].*plural expression.*\[Go, msgfmt" out &&
			test $(grep -c "plural expression" out) -eq 1 &&
			test_expect_code 1 git-po-helper $opts --no-go-format-check fr.po >out 2>&1 &&
			test_grep "PO header" out &&
			test_grep "ERROR.*\[fr.po:2\].*plural expression.*\[msgfmt\]" out &&
			test $(grep -c "plural expression" out) -eq 1 &&
			sed "/Plural-Forms/{h;s|(n > 1)|$expr|;G;}" valid >fr.po &&
			test_expect_code 1 git-po-helper $opts fr.po >out 2>&1 &&
			test_grep "header.duplicate duplicate Plural-Forms at lines 11 and 12" out &&
			test_grep "ERROR.*\[fr.po:1\].*plural expression.*\[Go\]" out &&
			test_grep "ERROR.*\[fr.po:2\].*plural expression.*\[msgfmt\]" out &&
			test $(grep -c "plural expression" out) -eq 2 || exit 1
		done
	)
'

trace_msgfmt () {
	cd inputs &&
	REAL_MSGFMT=$(command -v msgfmt) &&
	PATH="$PWD:$PATH" &&
	export REAL_MSGFMT PATH
}

check_po_inputs () {
	expected_status=$1 &&
	shift &&
	>calls &&
	test_expect_code "$expected_status" git-po-helper check-po --no-check-filter --pot-file=no "$@" >out 2>&1 &&
	test_cmp expected_calls calls &&
	sed -n "s/^.*ERROR *\[\(.*\):8\] *header\.locale-mismatch .*\[Git\]$/\1/p" out >actual &&
	test_cmp mismatches actual
}

test_expect_success "prepare identical catalogs and trace native PO checks" '
	mkdir -p inputs/po &&
	cp plurals/valid inputs/fr.po &&
	cp inputs/fr.po inputs/po/de.po &&
	cp inputs/fr.po inputs/po/es.po &&
	write_script inputs/msgfmt <<-\EOF
	for arg
	do
		case "$arg" in
		*.po) echo "$arg" >>calls ;;
		esac
	done
	exec "$REAL_MSGFMT" "$@"
	EOF
'

test_expect_success "check each explicit PO path once" '
	(
		trace_msgfmt &&
		echo po/de.po >expected_calls &&
		cp expected_calls mismatches &&
		check_po_inputs 1 po/de.po po/de.po
	)
'

test_expect_success "overlapping directories and files preserve the first occurrence" '
	(
		trace_msgfmt &&
		printf "%s\n" po/es.po po/de.po >expected_calls &&
		cp expected_calls mismatches &&
		check_po_inputs 1 po/es.po po &&
		printf "%s\n" po/de.po po/es.po >expected_calls &&
		cp expected_calls mismatches &&
		check_po_inputs 1 po po/es.po
	)
'

test_expect_success "retain distinct spellings, locales and access failures" '
	(
		trace_msgfmt &&
		>mismatches &&
		echo fr.po >expected_calls &&
		check_po_inputs 0 fr.po fr.po &&
		check_po_inputs 2 fr.po missing.po fr.po &&
		test_grep "cannot access .*missing.po" out &&
		printf "%s\n" fr.po ./fr.po >expected_calls &&
		check_po_inputs 0 fr.po ./fr.po &&
		echo po/de.po >mismatches &&
		printf "%s\n" fr.po po/de.po >expected_calls &&
		check_po_inputs 1 fr.po po/de.po &&
		printf "%s\n" po/de.po fr.po >expected_calls &&
		check_po_inputs 1 po/de.po fr.po &&
		cp po/de.po de.po &&
		printf "%s\n" po/de.po de.po ./de.po >expected_calls &&
		cp expected_calls mismatches &&
		check_po_inputs 1 po/de.po de.po ./de.po
	)
'

test_expect_success "header escapes and obsolete entries use physical lines without a template" '
	cat >fr.po <<-\EOF &&
	# File header
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"X-Test: split"
	"\\"
	"n literal\n"
	"Content-Type: text/plain; charset=UTF-8\n"

	#~ msgid "old"
	#~ msgstr "ancien"
	EOF
	for format in text markdown
	do
		test_expect_code 1 git $HELPER check-po -q --format=$format --no-check-filter --pot-file=no fr.po >out &&
		test_grep "fr.po:6.*header.escape" out &&
		test_grep "fr.po:3.*missing Language" out &&
		test_grep "fr.po:3.*missing Content-Transfer-Encoding" out &&
		test_grep "fr.po:10.*old" out || return 1
	done
'

test_done
