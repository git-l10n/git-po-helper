#!/bin/sh

test_description='team changes use final Git catalogs and registrations'

. ./lib/test-lib.sh

save_teams () {
	git add -A po &&
	env -u GIT_AUTHOR_DATE -u GIT_COMMITTER_DATE git commit -s \
		--author="$GIT_COMMITTER_NAME <$GIT_COMMITTER_EMAIL>" -m "l10n: update French team"
}

check_range () {
	git-po-helper check-commits --pot-file=no "$@" >out 2>&1
}

test_expect_success 'new catalog without a registry warns only under Git range policy' '
	mkdir po &&
	echo "*.po filter=gettext-no-location" >po/.gitattributes &&
	save_teams &&
	git tag start &&
	cat >po/fr.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: fr\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Plural-Forms: nplurals=2; plural=n > 1;\n"

	msgid "hello"
	msgstr "bonjour"
	EOF
	save_teams &&
	check_range start..HEAD &&
	test_grep "fr.po: no team registered" out &&
	test_grep "PASSED WITH WARNINGS" out &&
	check_range --policy=generic start..HEAD &&
	test_grep ! "no team registered" out &&
	check_range start..HEAD -- po/fr.po &&
	test_grep ! "no team registered" out
'

test_expect_success 'team added later in the range covers the catalog' '
	cat >po/TEAMS <<-\EOF &&
	Language:	fr
	Leader:		One <one AT example.org>
	Repository:	old
	EOF
	save_teams &&
	git tag registered &&
	check_range start..HEAD &&
	test_grep "new team .*fr" out &&
	test_grep ! "no team registered" out
'

test_expect_success 'member and equivalent email edits are silent' '
	sed "s/ AT /@/" po/TEAMS >tmp &&
	mv tmp po/TEAMS &&
	printf "Members:\tTwo <two@example.org>\n" >>po/TEAMS &&
	save_teams &&
	check_range registered..HEAD &&
	test_grep "Result: PASSED$" out
'

test_expect_success 'Markdown warns about a name change and repository move' '
	sed -e s/One/New/ -e s/old/new/ po/TEAMS >tmp &&
	mv tmp po/TEAMS &&
	save_teams &&
	check_range --format=markdown registered..HEAD &&
	test_grep "Leader changed" out &&
	test_grep "Repository changed" out &&
	test_grep "PASSED WITH WARNINGS" out &&
	test_grep ! "one@example.org" out
'

test_expect_success 'removing contacts warns and assigning a leader is informational' '
	printf "Language:\tfr\n" >po/TEAMS &&
	save_teams &&
	check_range HEAD~..HEAD &&
	test_grep "Leader removed" out &&
	test_grep "Repository removed" out &&
	printf "Members:\tTwo <two@example.org>\n" >>po/TEAMS &&
	save_teams &&
	check_range HEAD~..HEAD &&
	test_grep "Result: PASSED$" out &&
	git checkout registered -- po/TEAMS &&
	save_teams &&
	check_range HEAD~..HEAD &&
	test_grep "Leader assigned" out &&
	check_range registered..HEAD &&
	test_grep ! "Team changes" out
'

test_expect_success 'team removal warns only if the catalog survives' '
	echo "Language teams" >po/TEAMS &&
	save_teams &&
	check_range start..HEAD &&
	test_grep "no team registered" out &&
	check_range registered..HEAD &&
	test_grep "team removed for .*fr.po" out &&
	git checkout registered -- po/TEAMS &&
	save_teams &&
	check_range registered..HEAD &&
	test_grep ! "team removed" out &&
	echo "Language teams" >po/TEAMS &&
	git rm po/fr.po &&
	save_teams &&
	check_range registered..HEAD &&
	test_grep ! "team removed" out
'

test_expect_success 'duplicate registrations fail but can be repaired' '
	git checkout registered -- po/TEAMS &&
	printf "Language:\tfr\n" >>po/TEAMS &&
	save_teams &&
	test_expect_code 1 git-po-helper check-commits --pot-file=no HEAD~..HEAD >out 2>&1 &&
	test_grep "duplicate language" out &&
	git checkout registered -- po/TEAMS &&
	save_teams &&
	check_range HEAD~..HEAD &&
	test_grep ! "new team" out
'

test_expect_success 'adding a catalog while dropping its team warns only once' '
	git checkout registered -- po/fr.po &&
	echo "Language teams" >po/TEAMS &&
	save_teams &&
	check_range HEAD~..HEAD &&
	test_grep "team removed for .*fr.po" out &&
	test_grep ! "no team registered" out
'

test_done
