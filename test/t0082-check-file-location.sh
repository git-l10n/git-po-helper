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
	test_must_fail git -C workdir $HELPER check-po --report-typos=error $POT_NO \
		--report-file-locations=error po/zh_CN.po >out 2>&1 &&
	test_grep "No Git .*filter.* attribute" out &&
	test_grep "location comment not allowed" out &&
	test_grep "mismatched patterns" out
'

test_expect_success "staged location violations fail by default" '
	test_must_fail git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	test_grep "No Git .*filter.* attribute" out &&
	test_grep "ERROR .*location comment not allowed" out
'

test_expect_success "staged location violations warn or log at INFO without failing" '
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		--report-file-locations=warn po/zh_CN.po >out 2>&1 &&
	test_grep "WARNING .*location comment not allowed" out &&
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		--report-file-locations=none po/zh_CN.po >out 2>&1 &&
	test_grep "INFO .*location comment not allowed" out &&
	test_grep "WARNING .*No Git .*filter.* attribute" out
'

test_expect_success "--no-check-filter skips the violation and missing-filter advice" '
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		--no-check-filter po/zh_CN.po >out 2>&1 &&
	test_grep ! "PO filter" out &&
	test_grep ! "No Git .*filter.* attribute" out
'

cat >expect <<-\EOF
ℹ️ Syntax check with msgfmt
 INFO [zh_CN.po] 5282 translated messages.
❌ msgid/msgstr pattern check
 ERROR [zh_CN.po] pathspec: expected "prefix", found ""
 ERROR [zh_CN.po] >> msgid: invalid parameter for pathspec magic 'prefix'
 ERROR [zh_CN.po] >> msgstr: 路径规格包含无效的神奇前缀
 ERROR [zh_CN.po]
 ERROR [zh_CN.po] mismatched patterns: refs/remotes/
 ERROR [zh_CN.po] >> msgid: Note: A branch outside the refs/remotes/ hierarchy was not removed;
 ERROR [zh_CN.po] to delete it, use:
 ERROR [zh_CN.po] >> msgstr: 注意：ref/remotes 层级之外的一个分支未被移除。要删除它，使用：
 ERROR [zh_CN.po]
 ERROR [zh_CN.po] mismatched patterns: refs/remotes/
 ERROR [zh_CN.po] >> msgid: Note: Some branches outside the refs/remotes/ hierarchy were not removed;
 ERROR [zh_CN.po] to delete them, use:
 ERROR [zh_CN.po] >> msgstr: 注意：ref/remotes 层级之外的一些分支未被移除。要删除它们，使用：
 ERROR [zh_CN.po]
ERROR: check-po command failed
EOF

test_expect_success "zh_CN.po: remove locations" '
	(
		cd workdir &&
		echo "po/*.po filter=gettext-no-line-number" >>.gitattributes &&
		msgcat --add-location=file po/zh_CN.po -o po/zh_CN.poX &&
		mv po/zh_CN.poX po/zh_CN.po &&
		git add .gitattributes po/zh_CN.po
	) &&
	test_must_fail git -C workdir $HELPER check-po --report-typos=error $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "zh_CN.po: remove both files and locations" '
	(
		cd workdir &&
		echo "po/*.po filter=gettext-no-location" >.gitattributes &&
		msgcat --no-location po/zh_CN.po -o po/zh_CN.poX &&
		mv po/zh_CN.poX po/zh_CN.po &&
		git add .gitattributes po/zh_CN.po
	) &&
	test_must_fail git -C workdir $HELPER check-po --report-typos=error $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "missing filter alone warns and passes" '
	git -C workdir rm --cached -- .gitattributes &&
	git -C workdir $HELPER check-po --report-typos=none $POT_NO \
		po/zh_CN.po >out 2>&1 &&
	test_grep "WARNING .*No Git .*filter.* attribute" out &&
	test_grep ! "location comment not allowed" out
'

test_done
