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
	test_grep "Review required: directional override (U+202E)" out &&
	test_grep "Location: msgstr, characters 1–11" out &&
	test_grep ! "no comparable baseline" out &&
	test_grep ! "$rlo" out &&
	test_grep ! "$pdf" out &&
	git-po-helper check-po --policy=generic --pot-file=no po/fr.po >out 2>&1 &&
	test_grep ! "PO Unicode controls" out
'

test_expect_success 'comments alone do not introduce a new override' '
	unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
	echo "# comment" >>po/fr.po &&
	save_po &&
	check_range 0 --pot-file="$PWD/git.pot" &&
	test_grep ! "PO Unicode controls" out &&
	git-po-helper check-commits --pot-file=git.pot "$base..HEAD" >out 2>&1 &&
	test_grep ! "PO Unicode controls" out
'

test_expect_success 'changed scope appears once in Markdown without terminal effects' '
	unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
	translate "$rlo bonjour $pdf" &&
	save_po &&
	check_range 1 -v --pot-file="$PWD/git.pot" --no-go-format-check &&
	grep "Review required" out >actual &&
	test_line_count = 1 actual &&
	test_grep "added or changed" out &&
	test_grep "<U+202E> bonjour <U+202C>" out &&
	test_grep ! "$rlo" out &&
	test_grep ! "$pdf" out &&
	test_expect_code 1 git-po-helper check-commits -v --pot-file=git.pot "$base..HEAD" >out 2>&1 &&
	test_grep "added or changed" out &&
	check_range 1 --pot-file=no &&
	test_grep "Review required" out
'

test_expect_success 'historical ESC still fails after repair' '
	base=$(git rev-parse HEAD) &&
	translate "$esc[31mbonjour" &&
	save_po &&
	translate bonjour &&
	save_po &&
	check_range 1 --pot-file="$PWD/git.pot" &&
	test_grep "Unexpected control (U+001B)" out &&
	test_grep "<U+001B>\[31mbonjour" out &&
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
	grep "Review required" out >actual &&
	test_line_count = 1 actual &&
	test_grep ! "$rlo" out &&
	check_range 1 -v --pot-file="$PWD/git.pot" &&
	test_grep "added or changed" out &&
	test_grep ! "$pdf" out
'

test_expect_success 'zero-width spaces warn without failing' '
	space=$(printf "\342\200\213") &&
	translate "bon $space$space" &&
	git-po-helper check-po --policy=git-l10n --pot-file=git.pot po/fr.po >out 2>&1 &&
	grep "WARNING.*U+200B" out >actual &&
	test_line_count = 1 actual &&
	test_grep "2 consecutive zero-width spaces after an ordinary space (U+200B)" actual &&
	test_grep "Translation: bon <U+200B><U+200B>" out &&
	test_grep "Location: msgstr, characters 5–6" out &&
	test_grep ! "unicode\.invisible-added\|byte offset\|no comparable baseline\|SHA-256\|\[Git\]" out &&
	test_grep "keep the ordinary space" out &&
	test_grep ! "$space" out &&
	git-po-helper check-po --pot-file=git.pot po/fr.po >out 2>&1 &&
	grep "WARNING.*U+200B" out >default &&
	test_cmp actual default &&
	git-po-helper check-po -v --pot-file=git.pot po/fr.po >out 2>&1 &&
	test_grep "Rule: unicode.invisible-added" out &&
	test_grep "Sources: Git" out &&
	test_grep "characters 5–6, byte offset" out &&
	test_grep "Evidence: static check, no comparable baseline" out &&
	test_grep "POT git.pot SHA-256 " out &&
	git-po-helper check-po --policy=auto --no-go-format-check --pot-file=no po/fr.po >out 2>&1 &&
	test_grep "2 consecutive zero-width spaces" out &&
	test_grep ! "$space" out
'

test_expect_success 'a false or missing project cannot turn off Git Unicode checks' '
	space=$(printf "\342\200\213") &&
	for edit in "s/Version: Git/Version: Other/" "/Project-Id-Version/d"
	do
		translate "bon $space" &&
		sed "$edit" po/fr.po >tmp &&
		mv tmp po/fr.po &&
		test_expect_code 1 git-po-helper check-po --pot-file=no po/fr.po >out 2>&1 &&
		test_grep "header.project" out &&
		test_grep "U+200B" out || return 1
	done &&
	translate "bon $space" &&
	sed "s/Version: Git/Version: Other/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	git-po-helper check-po --policy=generic --pot-file=no po/fr.po >out 2>&1 &&
	test_grep ! "PO Unicode controls" out
'

test_expect_success 'default checks reuse the local template for source matches' '
	space=$(printf "\342\200\213") &&
	translate "bon$space" &&
	sed "s/hello/hello$space/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	sed "s/bon$space//" po/fr.po >space.pot &&
	git-po-helper check-po --pot-file=space.pot po/fr.po >out 2>&1 &&
	test_grep ! "PO Unicode controls" out &&
	test_when_finished "rm -f po/git.pot" &&
	cp space.pot po/git.pot &&
	git-po-helper check-po --pot-file=use_if_exist po/fr.po >out 2>&1 &&
	test_grep ! "PO Unicode controls" out &&
	git-po-helper check-po --pot-file=no po/fr.po >out 2>&1 &&
	test_grep "U+200B" out
'

test_expect_success 'zero-width spaces inside a Git option block strict checks' '
	space=$(printf "\342\200\213") &&
	translate "git push --fo${space}${space}rce" &&
	test_expect_code 1 git-po-helper check-po --policy=git-l10n --pot-file=git.pot \
		--report-typos=none po/fr.po >out 2>&1 &&
	grep "ERROR.*U+200B" out >actual &&
	test_line_count = 1 actual &&
	test_grep "inside a Git literal" actual &&
	test_expect_code 1 git-po-helper check-po --pot-file=no --report-typos=none po/fr.po >out 2>&1 &&
	test_grep "inside a Git literal" out &&
	test_grep ! "$space" out
'

test_expect_success 'an escaped NUL survives gettext truncation in diagnostics' '
	translate "bon\\000jour" &&
	test_expect_code 1 git-po-helper check-po --policy=git-l10n --pot-file=git.pot po/fr.po >out 2>&1 &&
	test_grep "Embedded NUL (U+0000)" out &&
	test_grep "Translation: bon<U+0000>" out &&
	test_grep "Location: msgstr, character 4" out
'

test_expect_success 'a non-Git project cannot bypass local, push or PR Unicode checks' '
	unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
	space=$(printf "\342\200\213") &&
	translate "bon $space" &&
	sed "s/Version: Git/Version: Other/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_po &&
	for event in "" push pull_request pull_request_target
	do
		test_expect_code 1 git-po-helper check-commits --github-action-event="$event" \
			--pot-file=no -- HEAD^..HEAD >out 2>&1 &&
		test_grep "header.project" out &&
		test_grep "U+200B" out || return 1
	done &&
	git-po-helper check-commits --policy=generic --github-action-event=push \
		--pot-file=no -- HEAD^..HEAD >out 2>&1 &&
	test_grep ! "PO Unicode controls" out
'

test_expect_success 'a zero-width space in an unchanged hostname only warns' '
	space=$(printf "\342\200\213") &&
	sed "s|hello|See https://example.org/|" header >po/fr.po &&
	printf "msgstr \"Voir https://example.%sorg/\"\n" "$space" >>po/fr.po &&
	check="git-po-helper check-po --pot-file=no --no-check-filter" &&
	for mode in none error
	do
		$check --report-typos="$mode" po/fr.po >out 2>&1 &&
		test_grep "WARNING.*U+200B" out &&
		test_grep "example.<U+200B>org" out &&
		test_grep ! "Git literal" out &&
		test_grep ! "mismatched patterns" out || return 1
	done &&
	test_expect_code 1 $check --policy=generic --report-typos=error po/fr.po >out 2>&1 &&
	test_grep "mismatched patterns: example.org" out &&
	test_grep ! "PO Unicode controls" out &&
	sed "/^msgstr /s/example/examplx/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	test_expect_code 1 $check --report-typos=error po/fr.po >out 2>&1 &&
	test_grep "mismatched patterns: .*example.org" out
'

test_done
