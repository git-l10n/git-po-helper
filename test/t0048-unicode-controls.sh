#!/bin/sh

test_description='Unicode control checks on Git translations'

. ./lib/test-lib.sh

save_po () {
	git add po &&
	git commit -s -m "l10n: update translations"
}

check_range () {
	expected=$1 &&
	shift &&
	head=$(git rev-parse HEAD) &&
	test_expect_code "$expected" git-po-helper check-commits \
		--github-action-event=pull_request_target "$@" -- "$base..$head" >out 2>&1
}

translate () {
	cat header >po/fr.po &&
	printf "msgstr \"%s\"\n" "$1" >>po/fr.po
}

test_expect_success 'prepare a fixed template and an existing directional override' '
	mkdir po &&
	echo "*.po filter=gettext-no-location" >po/.gitattributes &&
	cat >header <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: fr\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Plural-Forms: nplurals=2; plural=n > 1;\n"

	msgid "hello"
	EOF
	translate "" &&
	cp po/fr.po git.pot &&
	rlo=$(printf "\342\200\256") &&
	pdf=$(printf "\342\200\254") &&
	esc=$(printf "\033") &&
	translate "$rlo BONJOUR $pdf" &&
	save_po &&
	base=$(git rev-parse HEAD)
'

test_expect_success 'strict offline check blocks overrides without a baseline' '
	test_expect_code 1 git-po-helper check-po --policy=git-l10n --pot-file=git.pot \
		--no-go-format-check po/fr.po >out 2>&1 &&
	test_grep "review_required msgstr U+202E char=1..11" out &&
	test_grep "no comparable baseline" out &&
	test_grep ! "$rlo" out &&
	test_grep ! "$pdf" out &&
	git-po-helper check-po --policy=generic --pot-file=no po/fr.po >out 2>&1 &&
	test_grep ! "unicode\." out
'

test_expect_success 'comments alone do not introduce a new override' '
	echo "# comment" >>po/fr.po &&
	save_po &&
	check_range 0 --pot-file="$PWD/git.pot" &&
	test_grep ! "unicode\." out
'

test_expect_success 'changed scope appears once in Markdown without terminal effects' '
	translate "$rlo bonjour $pdf" &&
	save_po &&
	check_range 1 --pot-file="$PWD/git.pot" --no-go-format-check &&
	grep "unicode.invisible-added" out >actual &&
	test_line_count = 1 actual &&
	test_grep "added or changed" actual &&
	test_grep ! "$rlo" out &&
	test_grep ! "$pdf" out &&
	check_range 1 --pot-file=no &&
	test_grep "review_required" out
'

test_expect_success 'historical ESC still fails after repair' '
	base=$(git rev-parse HEAD) &&
	translate "$esc[31mbonjour" &&
	save_po &&
	translate bonjour &&
	save_po &&
	check_range 1 --pot-file="$PWD/git.pot" &&
	test_grep "unicode.control msgstr U+001B char=1 byte=" out &&
	test_grep ! "$esc" out
'

test_expect_success 'a merged override requires review even without template or format checks' '
	base=$(git rev-parse HEAD) &&
	git checkout -b directional &&
	translate "$rlo bonjour $pdf" &&
	save_po &&
	git checkout -b inherited "$base" &&
	git merge --no-ff -m "Merge translation" directional &&
	check_range 1 --pot-file=no --no-go-format-check &&
	grep "review_required" out >actual &&
	test_line_count = 1 actual &&
	test_grep ! "$rlo" out &&
	check_range 1 --pot-file="$PWD/git.pot" &&
	test_grep "added or changed" out &&
	test_grep ! "$pdf" out
'

test_expect_success 'zero-width spaces warn without failing' '
	space=$(printf "\342\200\213") &&
	translate "bon$space$space" &&
	git-po-helper check-po --policy=git-l10n --pot-file=git.pot po/fr.po >out 2>&1 &&
	grep "WARNING.*unicode.invisible-added" out >actual &&
	test_line_count = 2 actual &&
	test_grep ! "$space" out
'

test_expect_success 'an escaped NUL survives gettext truncation in diagnostics' '
	translate "bon\\000jour" &&
	test_expect_code 1 git-po-helper check-po --policy=git-l10n --pot-file=git.pot po/fr.po >out 2>&1 &&
	test_grep "unicode.control msgstr U+0000 char=4" out
'

test_done
