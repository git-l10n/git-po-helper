#!/bin/sh

test_description='translation regressions use final local and PR catalogs'

. ./lib/test-lib.sh

save_po () {
	git add -A po &&
	git commit -s -m "l10n: update translations"
}

check_pr () {
	expected=$1 &&
	shift &&
	head=$(git rev-parse HEAD) &&
	test_expect_code "$expected" git-po-helper check-commits --github-action-event=pull_request_target --pot-file="$PWD/git.pot" "$@" -- "$base..$head" >out 2>&1
}

test_expect_success 'set up a translated catalog and a fixed template' '
	mkdir po &&
	echo "*.po filter=gettext-no-location" >po/.gitattributes &&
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

	msgid "item"
	msgid_plural "items"
	msgstr[0] "article"
	msgstr[1] "articles"
	EOF
	sed -e "s/bonjour//" -e "s/articles*//" po/fr.po >git.pot &&
	save_po &&
	git tag start &&
	base=$(git rev-parse start)
'

test_expect_success 'clearing and marking fuzzy counts only one loss' '
	sed -e "/msgid \"hello\"/i\\
#, fuzzy
" -e "s/bonjour//" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_po &&
	check_pr 1 -vv &&
	test_grep "Translation matrix (base) -> (head):" out &&
	test_grep "(base):9 → (head):10" out &&
	test_grep ! "translation.new-fuzzy" out &&
	test_grep "Translation changes: added=0 removed=1 modified=0 unchanged=1" out &&
	test_grep "Translation regressions: lost=1 new-fuzzy=0 now-source=0" out
'

test_expect_success 'restoring the original blob leaves only edit history' '
	git checkout start -- po/fr.po &&
	save_po &&
	check_pr 0 &&
	test_grep "Translation history.*2 edit" out &&
	test_grep ! "Translation changes" out
'

test_expect_success 'target advance and intermediate edits do not change the baseline' '
	git checkout -b target start &&
	sed "s/bonjour/hello/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_po &&
	base=$(git rev-parse HEAD) &&
	git checkout - &&
	sed "s/bonjour/hello/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	git add po/fr.po &&
	git commit -s --author="$GIT_COMMITTER_NAME <$GIT_COMMITTER_EMAIL>" -m "l10n: update greeting" &&
	check_pr 0 &&
	sed -n "s/^\\([0-9][0-9]*\\. .*\\)/\\1/p" out >sections &&
	cat >expect <<-EOF &&
	1. Commit checks
	2. File checks
	3. Translation statistics
	4. Translation regressions
	5. Summary
	EOF
	test_cmp expect sections &&
	test_grep "Complete (base)  *Complete (head)" out &&
	test_grep "changed to match the source" out &&
	test_grep ! "WARNING — New-fuzzy" out &&
	test_grep ! "ERROR — Lost" out &&
	test_grep "⚠️ .*WARNING — Now-source" out &&
	tr "|" " " <out | sed "s/ *$//" >rows &&
	test_grep "fr  *3  *2  *2  *0  *0  *1  *1$" rows &&
	test_grep "msgfmt: 3 checks passed" out &&
	test_grep ! "Syntax check with msgfmt" out &&
	test "$(tail -n 1 out)" = "✅ Result: PASSED WITH WARNINGS" &&
	test_grep ! "Translation matrix" out &&
	base=$(git rev-parse start)
'

test_expect_success 'plural mapping change requires review and suppresses index loss' '
	git checkout -b mapping start &&
	sed -e "s/n > 1/n != 1/" -e "s/articles//" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_po &&
	check_pr 1 &&
	test_grep "review_required" out &&
	test_grep ! "Translation regressions:" out &&
	test_grep ! "translation.lost" out &&
	test_expect_code 0 git-po-helper check-commits --github-action-event=pull_request_target --pot-file=no -- "$base..HEAD" >out 2>&1 &&
	test_grep ! "Translation changes" out
'

test_expect_success 'delete and recreate preserves the original baseline' '
	git checkout -b recreate start &&
	git rm po/fr.po &&
	save_po &&
	git show start:po/fr.po >original &&
	sed "s/articles//" original >po/fr.po &&
	save_po &&
	check_pr 1 &&
	test_grep "ERROR — Lost" out &&
	test_grep "forms=\\[1\\]" out
'

test_expect_success 'a new language only reports current coverage' '
	git checkout -b added start &&
	sed "s/Language: fr/Language: it/" po/fr.po >po/it.po &&
	save_po &&
	check_pr 0 &&
	tr "|" " " <out | sed "s/ *$//" >rows &&
	test_grep "it  *1  *new  *2  *-  *-  *-  *-$" rows &&
	test_grep ! "Translation coverage (base):" out &&
	test_grep ! "Translation changes" out
'

test_expect_success 'inherited fuzzy content warns once even with Go format checks off' '
	git checkout -b fuzzy start &&
	sed "/msgid \"hello\"/i\\
#, fuzzy
" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_po &&
	git checkout -b inherited start &&
	git merge --no-ff --log -m "Merge fuzzy" fuzzy &&
	check_pr 0 -v --no-go-format-check &&
	test_grep "translation.new-fuzzy" out &&
	test_grep "Translation regressions: lost=0 new-fuzzy=1 now-source=0" out &&
	test_grep ! "translation.lost" out &&
	grep "Translation changes:" out >summary &&
	test_line_count = 1 summary &&
	git-po-helper check-po --pot-file=git.pot po/fr.po >out 2>&1 &&
	test_grep ! "Translation changes" out &&
	git-po-helper check-commits --github-action-event=push --pot-file=git.pot start..HEAD >out 2>&1 &&
	test_grep ! "Translation changes" out
'

test_expect_success 'a missing baseline blob is an execution error' '
	git checkout fuzzy &&
	oid=$(git rev-parse start:po/fr.po) &&
	obj=.git/objects/$(echo "$oid" | cut -c1-2)/$(echo "$oid" | cut -c3-) &&
	mv "$obj" saved-blob &&
	test_when_finished "mv saved-blob $obj" &&
	check_pr 2 -v &&
	test "$(tail -n 1 out)" = "❌ Result: INCOMPLETE" &&
	test_grep ! "check-commits command failed" out &&
	test_grep "Cannot read translation baseline" out &&
	test_grep "Translation coverage (head):" out
'

test_expect_success 'local two-dot ranges build once and compare the final blobs' '
	unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
	git checkout -b local start &&
	sed "s/Language: fr/Language: it/" po/fr.po >po/it.po &&
	sed "s/articles//" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_po &&
	printf "pot:\n\t@echo built >>builds\n\t@cp git.pot po/git.pot\n" >Makefile &&
	git checkout start -- po/fr.po &&
	test_expect_code 1 env -u MAKEFLAGS -u MFLAGS git-po-helper check-commits start..HEAD >out 2>err &&
	test_must_be_empty err &&
	test_grep "ERROR — Lost" out &&
	test_grep ! "WARNING — Now-source" out &&
	test_line_count = 1 builds &&
	test_grep "forms=\\[1\\]" out &&
	tr "|" " " <out | sed "s/ *$//" >rows &&
	test_grep "fr  *1  *2  *1  *0  *1  *0  *0$" rows &&
	test_grep "it  *1  *new  *2" rows &&
	test_grep "Total  *2  *-  *-  *0  *1  *0  *0$" rows &&
	test "$(tail -n 1 out)" = "❌ Result: FAILED" &&
	test_grep ! "check-commits command failed" out &&
	git checkout HEAD -- po/fr.po
'

test_expect_success 'local explicit templates and skipped comparisons' '
	unset GITHUB_ACTIONS GITHUB_EVENT_NAME &&
	test_expect_code 1 git-po-helper check-commits --no-go-format-check --pot-file=git.pot start..HEAD >out 2>&1 &&
	test_grep "translation.lost" out &&
	test_expect_code 1 git-po-helper check-commits -qq --pot-file=git.pot start..HEAD >out 2>err &&
	test_must_be_empty err &&
	test_grep ! "Result:" out &&
	test_grep "❌ ERROR: check-commits command failed" out &&
	git-po-helper check-commits --pot-file=no start..HEAD >out 2>&1 &&
	test_grep ! "Translation history" out &&
	test_grep ! "Translation changes" out &&
	git-po-helper check-commits --policy=generic --pot-file=git.pot start..HEAD >out 2>&1 &&
	test_grep ! "Translation changes" out &&
	git-po-helper check-commits --pot-file=git.pot start..HEAD -- po/fr.po >out 2>&1 &&
	test_grep ! "Translation changes" out &&
	test_line_count = 1 builds
'

test_expect_success 'warning examples are limited by rule and language only at normal verbosity' '
	git checkout -b examples start &&
	for n in 1 2 3 4 5 6
	do
		printf "\nmsgid \"test %s\"\nmsgstr \"essai %s\"\n" "$n" "$n" >>po/fr.po || return 1
	done &&
	save_po &&
	base=$(git rev-parse HEAD) &&
	sed "s/essai/test/" po/fr.po >tmp &&
	mv tmp po/fr.po &&
	sed -e "s/msgstr .*/msgstr \"\"/" po/fr.po >git.pot &&
	save_po &&
	check_pr 0 &&
	grep "^- (base):" out >warnings &&
	test_line_count = 5 warnings &&
	test_grep "1 more translation.now-source" out &&
	check_pr 0 -v &&
	grep "^- (base):" out >warnings &&
	test_line_count = 6 warnings &&
	test_grep ! "Translation matrix" out &&
	check_pr 0 -qq &&
	test_grep ! "translation.now-source" out &&
	test_grep ! "Translation statistics" out &&
	test_grep ! "Commit checks" out
'

test_done
