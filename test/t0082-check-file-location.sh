#!/bin/sh

test_description="check file-locations in po file"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	(
		cd workdir &&
		git checkout master &&
		test -f po/git.pot
	)
'

test_expect_success "zh_CN.po: has file-locations (--report-file-location=error)" '
	test_expect_code 1 git -C workdir $HELPER check-po --report-typos=error $POT_NO \
		--report-file-locations=error po/zh_CN.po >out 2>&1 &&
	test_grep "location comment contains line number" out &&
	test_grep "mismatched patterns" out
'

test_expect_success "staged location violations fail by default" '
	test_expect_code 1 git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	test_grep "ERROR .*location comment contains line number" out
'

test_expect_success "staged location violations warn or log at INFO without failing" '
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		--report-file-locations=warn po/zh_CN.po >out 2>&1 &&
	test_grep "WARNING .*location comment contains line number" out &&
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		--report-file-locations=none po/zh_CN.po >out 2>&1 &&
	test_grep "INFO .*location comment contains line number" out
'

test_expect_success "--no-check-filter skips the violation and missing-filter advice" '
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		--no-check-filter po/zh_CN.po >out 2>&1 &&
	test_grep ! "PO filter" out &&
	test_grep ! "location comment contains line number" out
'

cat >expect <<-\EOF
❌ msgid/msgstr pattern check
EOF
expect_typo_rows ERROR po/zh_CN.po >>expect <<-\EOF
pathspec: expected "prefix", found ""
>> msgid: invalid parameter for pathspec magic 'prefix'
>> msgstr: 路径规格包含无效的神奇前缀

msgstr[0] mismatched patterns: refs/remotes/
>> msgid: Note: A branch outside the refs/remotes/ hierarchy was not removed;
to delete it, use:
>> msgstr: 注意：ref/remotes 层级之外的一个分支未被移除。要删除它，使用：

msgstr[1] mismatched patterns: refs/remotes/
>> msgid: Note: Some branches outside the refs/remotes/ hierarchy were not removed;
to delete them, use:
>> msgstr: 注意：ref/remotes 层级之外的一些分支未被移除。要删除它们，使用：

EOF
cat >>expect <<-\EOF

Translation statistics

File Translated Fuzzy Untranslated
po/zh_CN.po 5282 0 0

Summary

Check Result
Files 1 checked, 1 failed
Syntax 1 passed
Errors 3
Pattern checks 3 errors

Failures

- po/zh_CN.po: 3 pattern issues

❌ Result: FAILED
EOF

# msgcat changes wrapping and comment counts across gettext releases.
compare_typo_locations () {
	awk '
		/^msgid / { entry = NR }
		/invalid parameter for pathspec magic/ { pathspec = entry }
		/A branch outside the refs\/remotes\/ hierarchy/ { branch = entry }
		END {
			if (!pathspec || !branch) exit 1
			print "/] pathspec$/s/po]/po:" pathspec "]/"
			print "/] msgstr\\[/s/po]/po:" branch "]/"
		}
	' workdir/po/zh_CN.po >locations.sed &&
	sed -f locations.sed expect >located &&
	test_cmp located actual
}

test_expect_success "zh_CN.po: remove locations" '
	(
		cd workdir &&
		echo "po/*.po filter=gettext-no-line-number" >>.gitattributes &&
		echo "*.po filter=gettext-no-line-number" >po/.gitattributes &&
		msgcat --add-location=file po/zh_CN.po -o po/zh_CN.poX &&
		mv po/zh_CN.poX po/zh_CN.po &&
		git add .gitattributes po/.gitattributes po/zh_CN.po
	) &&
	test_must_fail git -C workdir $HELPER check-po --report-typos=error $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	compare_typo_locations
'

test_expect_success "zh_CN.po: remove both files and locations" '
	(
		cd workdir &&
		echo "po/*.po filter=gettext-no-location" >.gitattributes &&
		echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		msgcat --no-location po/zh_CN.po -o po/zh_CN.poX &&
		mv po/zh_CN.poX po/zh_CN.po &&
		git add .gitattributes po/.gitattributes po/zh_CN.po
	) &&
	test_must_fail git -C workdir $HELPER check-po --report-typos=error $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	compare_typo_locations
'

test_expect_success "missing filter fails for a PO without locations" '
	git -C workdir rm --cached -- .gitattributes po/.gitattributes &&
	test_must_fail git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	test_grep "ERROR .*Git filter mismatch" out &&
	test_grep "^  *Expected: \"gettext-no-location\"" out &&
	test_grep "^  *Found: \"unspecified\"" out &&
	test_grep "^  *git check-attr --cached filter -- .*po/zh_CN.po" out &&
	git -C workdir $HELPER check-po -qq --report-typos=none --report-file-locations=none \
		$POT_NO po/zh_CN.po >out 2>&1 &&
	test_grep "INFO .*Git filter mismatch" out &&
	test_grep "^  *Fix: .*gitattributes" out
'

test_expect_success "conflicts differ from missing files even with location reporting disabled" '
	(
		cd workdir &&
		oid=$(git rev-parse :po/zh_CN.po) &&
		git update-index --force-remove po/zh_CN.po &&
		printf "100644 %s 2\tpo/zh_CN.po\n" "$oid" | git update-index --index-info &&
		test_expect_code 2 git $HELPER check-po -qq --report-file-locations=none \
			$POT_NO po/zh_CN.po >out 2>&1 &&
		test_grep "ERROR .*No stage-0 index entry" out &&
		test_grep "^  *Fix: Resolve the merge conflict" out &&
		git add po/zh_CN.po
	)
'

test_expect_success "clean filter normalizes the index while typos use the working tree" '
	git init clean-repo &&
	(
		cd clean-repo &&
		mkdir po &&
		echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		git config filter.gettext-no-location.clean "msgcat --no-location -" &&
		git config filter.gettext-no-location.required true &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: zh_CN\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		#: main.c:42
		msgid "exit code $res from $command is < 0 or >= 128"
		msgstr "exit code $res from $command is < 0 or >= 128"
		EOF
		git add po/.gitattributes po/zh_CN.po &&
		git show :po/zh_CN.po >staged &&
		test_grep ! "^#:" staged &&
		test_grep "^#: main.c:42" po/zh_CN.po &&
		sed "s/^msgstr .*exit code.*/msgstr \"incorrect translation\"/" \
			po/zh_CN.po >changed &&
		mv changed po/zh_CN.po &&
		echo "*.po filter=gettext-no-line-number" >po/.gitattributes &&
		unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
		test_expect_code 1 git $HELPER check-po $POT_NO po/zh_CN.po >out 2>&1 &&
		test_grep "ERROR .*mismatched patterns" out &&
		test_grep ! "PO filter" out &&
		GITHUB_ACTIONS=true &&
		export GITHUB_ACTIONS &&
		git $HELPER check-po $POT_NO po/zh_CN.po >out 2>&1 &&
		test_grep "WARNING .*mismatched patterns" out &&
		test_expect_code 1 git $HELPER check-po --report-typos=error $POT_NO \
			po/zh_CN.po >out 2>&1 &&
		test_grep "ERROR .*mismatched patterns" out &&
		test_grep ! "PO filter" out &&
		git rm -f --cached -- po/zh_CN.po &&
		test_expect_code 2 git $HELPER check-po --report-typos=error $POT_NO \
			po/zh_CN.po >out 2>&1 &&
		test_grep "ERROR .*No stage-0 index entry" out &&
		test_grep "^  *Fix: Stage the PO file" out &&
		test_grep "ERROR .*mismatched patterns" out &&
		test_expect_code 2 git $HELPER check-po --report-file-locations=none \
			$POT_NO po/zh_CN.po >out 2>&1 &&
		test_grep "No stage-0 index entry" out &&
		git $HELPER check-po --no-check-filter $POT_NO po/zh_CN.po &&
		git show :po/.gitattributes >po/.gitattributes &&
		git add po/zh_CN.po &&
		git $HELPER check-po $POT_NO po/zh_CN.po &&
		test_expect_code 2 git $HELPER check-po --report-typos=error $POT_NO \
			po/zh_CN.po missing.po >out 2>&1 &&
		test_grep "ERROR .*mismatched patterns" out &&
		test_expect_code 2 git $HELPER check-po --report-typos=error $POT_NO \
			missing.po po/zh_CN.po >out 2>&1 &&
		test_grep "ERROR .*mismatched patterns" out
	)
'

test_expect_success "check-po detects the first location in a headerless index blob" '
	git init headerless-repo &&
	(
		cd headerless-repo &&
		mkdir po &&
		echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		git config filter.gettext-no-location.clean cat &&
		cat >expected-index <<-\EOF &&
		#: main.c:42
		msgid "Hello"
		msgstr "Ni hao"
		EOF
		cp expected-index po/zh_CN.po &&
		git add po/.gitattributes po/zh_CN.po &&
		git show :po/zh_CN.po >staged &&
		test_cmp expected-index staged &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: zh_CN\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "Hello"
		msgstr "Ni hao"
		EOF
		git $HELPER check-po --no-check-filter $POT_NO po/zh_CN.po >out 2>&1 &&
		test_must_fail git $HELPER check-po $POT_NO po/zh_CN.po >out 2>&1 &&
		test_grep "PO filter (.gitattributes, index)" out &&
		test_grep "ERROR .*location comment contains line number.*main.c:42" out
	)
'

test_done
