#!/bin/sh

test_description="test git-po-helper update"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	test -f workdir/po/git.pot
'

test_expect_success "reject invalid template options before processing inputs" '
	cp workdir/po/zh_CN.po original &&
	mkdir bin &&
	write_script bin/msgfmt <<-\EOF &&
	echo called >"$MARKER"
	exit 1
	EOF
	(
		MARKER="$PWD/called" &&
		PATH="$PWD/bin:$PATH" &&
		export MARKER PATH &&
		for mode in "" -q -qq -v
		do
			for args in "check-po po/zh_CN.po po/fr.po" "check-commits HEAD..HEAD" "update po/zh_CN.po"
			do
				test_expect_code 2 git -C workdir $HELPER $mode --pot-file=buid $args >out 2>err &&
				test_must_be_empty out &&
				case "$args:$mode" in
				check-commits*:|check-commits*:-v)
					test_line_count = 2 err &&
					test "$(tail -n 1 err)" = "❌ Result: INCOMPLETE" ;;
				*) test_line_count = 1 err ;;
				esac &&
				grep -E "^(❌ )?ERROR: invalid --pot-file value .*buid.*use_if_exist.*path" err ||
				return 1
			done
		done
	) &&
	test_path_is_missing called &&
	test_cmp original workdir/po/zh_CN.po &&
	git -C workdir $HELPER check-commits --pot-file=po/git.pot HEAD..HEAD
'

test_expect_success "update: zh_CN.po not exist" '
	rm workdir/po/zh_CN.po &&
	test_must_fail git -C workdir $HELPER update --pot-file=po/git.pot \
		po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-\EOF &&
	ERROR: fail to update "po/zh_CN.po", does not exist
	ERROR: update command failed
	EOF

	test_cmp expect actual
'

test_expect_success "fail to update zh_CN: bad syntax of zh_CN.po" '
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

	test_must_fail git -C workdir $HELPER update --pot-file=po/git.pot \
		po/zh_CN.po >out 2>&1 &&
	grep "end-of-line within string" out |
		sed "s#.*/\\(po/zh_CN.po\\)#\\1#" >actual &&
	grep "^ERROR:" out | make_user_friendly_and_stable_output >>actual &&

	cat >expect <<-\EOF &&
	po/zh_CN.po:25: end-of-line within string
	ERROR: msgmerge failed for "po/zh_CN.po": exit status 1
	ERROR: update command failed
	EOF

	test_cmp expect actual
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

	msgid "po-helper test: not a real l10n message: xyz"
	msgstr "po-helper 测试：不是一个真正的本地化字符串: xyz"
	EOF

	git -C workdir $HELPER update --pot-file=po/git.pot po/zh_CN.po
'

test_expect_success "check update of zh_CN.po" '
	grep -A1 "more than one .* given, using the first" \
		workdir/po/zh_CN.po >actual &&

	cat >expect <<-\EOF &&
	msgid "more than one receivepack given, using the first"
	msgstr "提供了一个以上的 receivepack，使用第一个"
	--
	msgid "more than one uploadpack given, using the first"
	msgstr "提供了一个以上的 uploadpack，使用第一个"
	EOF

	test_cmp expect actual &&

	grep -A1 "po-helper test: " workdir/po/zh_CN.po >actual &&

	# Mark as obsolete
	cat >expect <<-\EOF &&
	#~ msgid "po-helper test: not a real l10n message: xyz"
	#~ msgstr "po-helper 测试：不是一个真正的本地化字符串: xyz"
	EOF

	test_cmp expect actual
'

test_expect_success "update zh_CN with file and location" '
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
	EOF

	git -C workdir $HELPER update --pot-file=po/git.pot po/zh_CN.po &&

	grep "^#: builtin/clean.c" workdir/po/zh_CN.po >output &&
	sort output | head -1 >actual &&
	cat >expect <<-EOF &&
	#: builtin/clean.c:29
	EOF
	test_cmp expect actual
'

test_expect_success "update zh_CN --no-line-number" '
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
	EOF

	git -C workdir $HELPER update --pot-file=po/git.pot --no-line-number po/zh_CN.po &&

	grep "^#: builtin/clean.c" workdir/po/zh_CN.po >output &&
	sort output | head -1 >actual &&
	cat >expect <<-EOF &&
	#: builtin/clean.c
	EOF
	test_cmp expect actual
'

test_expect_success "update zh_CN --no-location" '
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
	EOF

	git -C workdir $HELPER update --pot-file=po/git.pot --no-location po/zh_CN.po &&
	test_must_fail grep "^#: builtin/clean.c" workdir/po/zh_CN.po
'

test_expect_success "update from po/ with shorthand path (cwd in po/)" '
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
	msgstr "po-helper 测试：不是一个真正的本地化字符串: xyz"
	EOF
	(
		cd workdir/po &&
		git -C . $HELPER update --pot-file=git.pot zh_CN.po
	) &&
	(
		cd workdir/po &&
		git -C . $HELPER update --pot-file=git.pot ./zh_CN.po
	)
'

test_expect_success "update only checks PO syntax" '
	cp workdir/po/zh_CN.po workdir/po/invalid.po &&
	git -C workdir $HELPER update --pot-file=po/git.pot po/invalid.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	grep "Syntax check with msgfmt" actual &&
	! grep -E "invalid language code|ERROR" actual
'

test_expect_success "update saves a PO with a mismatched Git option" '
	cat >workdir/po/options.pot <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Content-Type: text/plain; charset=UTF-8\n"

	msgid "use --force"
	msgstr ""

	msgid "added by the POT"
	msgstr ""
	EOF
	sed -e "/^msgid \"added by the POT\"/,\$d" \
		-e "/^msgid \"use --force\"/{n;s/.*/msgstr \"use --quiet\"/;}" \
		workdir/po/options.pot >workdir/po/en.po &&
	git -C workdir $HELPER update --pot-file=po/options.pot po/en.po >out 2>&1 &&
	grep "^msgid \"added by the POT\"$" workdir/po/en.po &&
	grep "Syntax check with msgfmt" out &&
	! grep -E "msgid/msgstr pattern check|PO filter|Incomplete translations" out &&
	test_must_fail git -C workdir $HELPER check-po --pot-file=no \
		--report-file-locations=none --report-typos=error po/en.po >out 2>&1 &&
	grep "mismatched patterns: --force, --quiet" out
'

test_expect_success "update requires a POT path when the project name is missing" '
	sed "/^\"Project-Id-Version:/d" workdir/po/zh_CN.po >workdir/po/fr.po &&
	test_must_fail git -C workdir $HELPER update po/fr.po >out 2>&1 &&
	grep "missing project name in Project-Id-Version; specify a POT file with --pot-file=<path>" out &&
	git -C workdir $HELPER update --pot-file=po/git.pot po/fr.po
'

test_expect_success "update fails when msgfmt rejects a format string" '
	cat >workdir/po/format.pot <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Content-Type: text/plain; charset=UTF-8\n"

	#, c-format
	msgid "value: %s"
	msgstr ""
	EOF
	sed "\$s/.*/msgstr \"value: %d\"/" workdir/po/format.pot >workdir/po/en.po &&
	test_expect_code 1 git -C workdir $HELPER -v check-po --no-check-filter \
		--pot-file=no po/en.po >out 2>&1 &&
	grep "format specifications in .msgid. and .msgstr. for argument 1 are not the same" out &&
	test_expect_code 2 git -C workdir $HELPER -v update --pot-file=po/format.pot po/en.po >out 2>&1 &&
	grep "format specifications in .msgid. and .msgstr. for argument 1 are not the same" out &&
	grep "update command failed" out &&
	sed "\$s/.*/msgstr \"missing argument\"/" workdir/po/format.pot >workdir/po/en.po &&
	test_expect_code 1 git -C workdir $HELPER check-po --no-check-filter --pot-file=no po/en.po &&
	test_expect_code 2 git -C workdir $HELPER update --pot-file=po/format.pot po/en.po &&
	sed "\$s/.*/msgstr \"value: %s\"/" workdir/po/format.pot >workdir/po/en.po &&
	git -C workdir $HELPER update --pot-file=po/format.pot po/en.po
'

test_expect_success "update stops at the first failure and preserves installed files" '
	mkdir batch &&
	write_script batch/msgmerge <<-\EOF &&
	echo "merge $3" >>calls
	cat merged >"$2" || exit 1
	test "$FAIL" != "merge:$3"
	EOF
	write_script batch/msgfmt <<-\EOF &&
	test "$1" != --version || exec "$REAL_MSGFMT" "$@"
	echo "check $5" >>calls
	case "$FAIL" in
	reject:"$5") echo "msgfmt: found 1 fatal error" >&2; exit 1 ;;
	error:"$5") exit 2 ;;
	esac
	exit 0
	EOF
	(
		cd batch &&
		REAL_MSGFMT=$(command -v msgfmt) &&
		PATH="$PWD:$PATH" &&
		export PATH REAL_MSGFMT FAIL &&
		cp ../workdir/po/zh_CN.po original &&
		(echo "# merged" && cat original) >merged &&
		for flag in "" --no-go-format-check=false --no-go-format-check --no-go-format-check=true
		do
			for file in fr.po de.po
			do
				for fault in merge reject error
				do
					FAIL=$fault:$file &&
					cp original fr.po && cp original de.po && cp original zh_CN.po &&
					>calls &&
					test_expect_code 2 git $HELPER update $flag --pot-file=../workdir/po/git.pot fr.po de.po zh_CN.po >out 2>&1 &&
					>expect &&
					if test "$file" = de.po
					then
						echo "merge fr.po" >>expect &&
						echo "check fr.po" >>expect &&
						test_cmp merged fr.po
					else
						test_cmp original de.po
					fi &&
					echo "merge $file" >>expect &&
					if test "$fault" = merge
					then
						test_cmp original "$file"
					else
						echo "check $file" >>expect &&
						test_cmp merged "$file" &&
						case "$flag" in
						""|*=false) grep "was updated" out ;;
						*) ! grep "was updated" out ;;
						esac
					fi &&
					test_cmp expect calls &&
					test_cmp original zh_CN.po || exit 1
				done
			done
		done
	)
'

test_done
