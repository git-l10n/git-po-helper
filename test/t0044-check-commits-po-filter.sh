#!/bin/sh

test_description="check-commits PO filter policy uses repo path (git check-attr only)"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir
'

# Use core.attributesfile so *.po filter applies without committing a root
# .gitattributes file (which would fail the "only po/" l10n change rule).
test_expect_success "check-commits passes when gettext-no-location and no #: lines" '
	(
		cd workdir &&
		printf "%s\n" "po/*.po filter=gettext-no-location" >extra-attrs &&
		git config core.attributesfile "$(pwd)/extra-attrs" &&
		cat >po/sw.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Content-Type: text/plain; charset=UTF-8\n"

	msgid "probe-filter-msg"
	msgstr "probe-filter-msg"
	EOF
		git add po/sw.po &&
		cat >.git/commit-message <<-\EOF &&
		l10n: test: add sw.po under gettext-no-location filter

		Signed-off-by: Author <author@example.com>
		EOF
		test_tick &&
		git commit -F .git/commit-message
	) &&
	git -C workdir $HELPER \
		check-commits --report-file-locations=error $POT_NO HEAD~..HEAD >out 2>&1
'

test_expect_success "a repaired PO still fails when the range includes its bad commit" '
	(
		cd workdir &&
		cp po/sw.po good.po &&
		sed "/^msgid \"probe-filter-msg\"/i\\
#: main.c:42
" good.po >po/sw.po &&
		git add po/sw.po &&
		test_tick &&
		git commit -s -m "l10n: add a numbered reference" &&
		cp good.po po/sw.po &&
		git add po/sw.po &&
		test_tick &&
		git commit -s -m "l10n: remove the numbered reference"
	) &&
	git -C workdir $HELPER check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	test_must_fail git -C workdir $HELPER check-commits $POT_NO HEAD~2..HEAD >out 2>&1 &&
	test_grep "ERROR .*location comment contains line number" out &&
	git -C workdir $HELPER check-commits --report-file-locations=warn \
		$POT_NO HEAD~2..HEAD >out 2>&1 &&
	test_grep "WARNING .*location comment contains line number" out &&
	git -C workdir $HELPER check-commits --report-file-locations=none \
		$POT_NO HEAD~2..HEAD >out 2>&1 &&
	test_grep "INFO .*location comment contains line number" out &&
	git -C workdir $HELPER check-commits --no-check-filter \
		$POT_NO HEAD~2..HEAD >out 2>&1 &&
	test_grep ! "PO filter" out
'

test_expect_success "stage and commit a numbered reference immediately after the header" '
	(
		cd workdir &&
		git config filter.gettext-no-location.clean cat &&
		cat >po/sw.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Content-Type: text/plain; charset=UTF-8\n"
		#: main.c:42
		msgid "probe-filter-msg"
		msgstr "probe-filter-msg"
		EOF
		git add po/sw.po &&
		test_tick &&
		git commit -s -m "l10n: add reference after the PO header"
	)
'

test_expect_success "check-po detects the first location without a blank separator" '
	test_must_fail git -C workdir $HELPER check-po $POT_NO po/sw.po >out 2>&1 &&
	test_grep "ERROR .*location comment contains line number.*main.c:42" out
'

test_expect_success "check-commits detects the first location without a blank separator" '
	test_must_fail git -C workdir $HELPER check-commits $POT_NO HEAD~..HEAD >out 2>&1 &&
	test_grep "ERROR .*location comment contains line number.*main.c:42" out
'

test_done
