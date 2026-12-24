#!/bin/sh

test_description="tree collisions and attributes"

. ./lib/test-lib.sh

. "$TEST_DIRECTORY/lib/lib-tree-policy.sh"

test_expect_success "PR checks case collisions against unchanged names" '
	mkdir collision &&
	(
		cd collision &&
		setup_tree &&
		git config core.ignorecase false &&
		oid=$(git rev-parse HEAD:po/fr.po) &&
		git update-index --add --cacheinfo 100644,$oid,po/FR.po &&
		git commit -m base2 &&
		git tag -f base &&
		changed=$(printf different | git hash-object -w --stdin) &&
		git update-index --cacheinfo 100644,$changed,po/fr.po &&
		git commit -s -m "l10n: update" &&
		check_range 1 &&
		test_grep "tree.path-denied .*fr.po.*case collision" out &&
		test_grep ! "fr.po@" out
	)
'

test_expect_success "nested names and parent directories collide with unchanged siblings" '
	mkdir nested-case &&
	(
		cd nested-case &&
		setup_tree &&
		git config core.ignorecase false &&
		oid=$(git rev-parse HEAD:po/fr.po) &&
		git update-index --add --cacheinfo 100644,$oid,po/nested/A &&
		git update-index --add --cacheinfo 100644,$oid,docs/Guide/one &&
		git commit -m base2 &&
		git tag -f base &&
		git update-index --add --cacheinfo 100644,$oid,po/nested/a &&
		git update-index --add --cacheinfo 100644,$oid,docs/guide/two &&
		git commit -s -m "l10n: add files" &&
		check_range 1 &&
		test_grep "tree.path-denied history .*po/nested/a.*case collision" out &&
		test_grep "tree.path-denied final .*docs/guide/two.*case collision" out
	)
'

test_expect_success "a directory replacing a catalog does not suppress other POT checks" '
	mkdir mixed-template &&
	(
		cd mixed-template &&
		setup_tree &&
		git mv po/fr.po po/de.po &&
		sed "s/Language: fr/Language: de/" po/de.po >changed &&
		mv changed po/de.po &&
		mkdir po/fr.po &&
		echo text >po/fr.po/file &&
		save_tree &&
		check_range 2 --pot-file=missing.pot &&
		test_grep "tree.mode-invalid final .*po/fr.po" out &&
		test_grep "de.po@.*missing.pot" out &&
		test_grep ! "fr.po@.*missing.pot" out
	)
'

test_expect_success "an unsupported filter does not suppress POT errors" '
	mkdir filter-template &&
	(
		cd filter-template &&
		setup_tree &&
		echo >>po/it.po &&
		save_tree &&
		check_range 2 --pot-file=missing.pot &&
		test_grep "tree.path-denied .*it.po.*unsupported filter" out &&
		test_grep "it.po@.*missing.pot" out
	)
'

test_expect_success "--no-check-filter accepts historical translations without attributes" '
	mkdir historical &&
	(
		cd historical &&
		git init &&
		git commit --allow-empty -m base &&
		git tag base &&
		mkdir po &&
		cat >po/fr.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: fr\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		#: source.c:42
		msgid "hello"
		msgstr "bonjour"
		EOF
		save_tree &&
		git commit --allow-empty -s -m "l10n: later" &&
		check_range 1 &&
		test_grep "unsupported filter .*unspecified" out &&
		test_grep "location comment contains line number" out &&
		check_range 0 --no-check-filter &&
		test_grep "2 of 2 commits checked" out &&
		test_grep ! -E "unsupported filter|PO filter|location comment" out &&
		check_range 2 --no-check-filter --pot-file=missing.pot &&
		test_grep "fr.po@.*missing.pot" out
	)
'

test_expect_success "--no-check-filter still reports syntax errors" '
	mkdir unset &&
	(
		cd unset &&
		git init &&
		git commit --allow-empty -m base &&
		base=$(git rev-parse HEAD) &&
		mkdir po &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		save_tree &&
		head=$(git rev-parse HEAD) &&
		test_expect_code 1 git po-helper check-commits --pot-file=no --no-check-filter --report-file-locations=none --github-action-event=pull_request_target -- "$base..$head" >out 2>&1 &&
		test_grep ! "unsupported filter" out &&
		test_grep "ERROR .*fr.po@.*missing .*msgstr" out
	)
'

test_expect_success "failed attribute lookup takes precedence over review" '
	mkdir fail-attr &&
	(
		cd fail-attr &&
		setup_tree &&
		echo >>po/fr.po &&
		echo docs >po/README.md &&
		save_tree &&
		real_git=$(command -v git) &&
		mkdir bin &&
		write_script bin/git <<-EOF &&
		case "\$*" in
		*check-attr*) exit 1 ;;
		esac
		exec "$real_git" "\$@"
		EOF
		PATH="$PWD/bin:$PATH" &&
		export PATH &&
		check_range 2 &&
		test_grep "tree.review-required .*README" out &&
		test_grep "git check-attr failed" out &&
		test_grep "Incomplete range coverage" out &&
		check_range 0 --no-check-filter &&
		test_grep "tree.review-required .*README" out
	)
'

test_expect_success "registry validation checks new teams against the first parent" '
	mkdir registry &&
	(
		cd registry &&
		setup_tree &&
		printf "Language:\tzz (Existing)\n" >po/TEAMS &&
		save_tree &&
		git tag -f base &&
		printf "\nLanguage:\tww (New)\n" >>po/TEAMS &&
		save_tree &&
		check_range 1 &&
		test_grep ! "tree.review-required .*TEAMS" out &&
		test_grep "ww (New).*needs a valid Leader" out &&
		test_grep ! "zz (Existing)" out
	)
'

test_expect_success "only documentation and ignore rules warn alongside a valid team" '
	mkdir review &&
	(
		cd review &&
		setup_tree &&
		printf "Language:\tfr (French)\nLeader:\t\tTester <tester@example.com>\n" >po/TEAMS &&
		echo instructions >po/AGENTS.md &&
		echo "*.mo" >po/.gitignore &&
		save_tree &&
		check_range 0 &&
		test_grep ! "tree.review-required .*TEAMS" out &&
		for file in AGENTS.md .gitignore
		do
			test_grep "WARNING: tree.review-required .*po/$file" out || exit 1
		done &&
		test_grep ! "ERROR" out &&
		git rm po/TEAMS po/.gitattributes &&
		save_tree &&
		check_range 1 &&
		test_grep "tree.path-denied .*cannot delete po/TEAMS" out &&
		test_grep "tree.path-denied .*cannot delete po/.gitattributes" out
	)
'

test_expect_success "isolated attribute checks retain alternate objects but ignore local overrides" '
	mkdir origin-alt &&
	(
		cd origin-alt &&
		setup_tree &&
		echo >>po/fr.po &&
		save_tree &&
		base=$(git rev-parse base) &&
		head=$(git rev-parse HEAD) &&
		objects="$PWD/.git/objects" &&
		git init ../alternate &&
		cd ../alternate &&
		GIT_ALTERNATE_OBJECT_DIRECTORIES="$objects" &&
		export GIT_ALTERNATE_OBJECT_DIRECTORIES &&
		git update-ref HEAD "$head" &&
		git tag base "$base" &&
		echo "po/fr.po -filter" >.git/info/attributes &&
		check_range 0 &&
		test_grep "fr.po@" out &&
		test_grep ! "unsupported filter" out
	)
'

test_expect_success "an unsupported filter is reported once per snapshot" '
	mkdir once &&
	(
		cd once &&
		setup_tree &&
		echo >>po/it.po &&
		save_tree &&
		check_range 1 &&
		test_grep "tree.path-denied history .*it.po.*unsupported filter" out &&
		test $(grep -c "unsupported filter" out) -eq 1 &&
		base=$(git rev-parse base) &&
		head=$(git rev-parse HEAD) &&
		test_expect_code 2 git-po-helper check-commits --pot-file=missing.pot --github-action-event=pull_request_target -- "$base..$head" >out 2>&1 &&
		test $(grep -c "unsupported filter" out) -eq 1 &&
		test_grep "it.po@.*missing.pot" out
	)
'

test_expect_success "unsafe attributes still expose catalog, TEAMS and POT errors" '
	mkdir unsafe-attrs &&
	(
		cd unsafe-attrs &&
		setup_tree &&
		printf "Language:\tfr (French)\nLeader:\t\tTester <tester@example.com>\n" >po/TEAMS &&
		git add po/TEAMS &&
		git commit -s -m "l10n: teams" &&
		git tag -f base &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		printf "\nLanguage:\tww (New)\n" >>po/TEAMS &&
		oid=$(printf attr | git hash-object -w --stdin) &&
		git update-index --add --cacheinfo 120000,$oid,po/.gitattributes &&
		git add po/fr.po po/TEAMS &&
		git commit -s -m "l10n: mixed" &&
		check_range 1 &&
		test_grep "tree.mode-invalid .*po/.gitattributes" out &&
		test_grep "ERROR .*fr.po@.*missing .*msgstr" out &&
		test_grep "ww (New).*needs a valid Leader" out &&
		test_grep ! "unsupported filter" out &&
		base=$(git rev-parse base) &&
		head=$(git rev-parse HEAD) &&
		test_expect_code 2 git-po-helper check-commits --pot-file=missing.pot --github-action-event=pull_request_target -- "$base..$head" >out 2>&1 &&
		test_grep "fr.po@" out &&
		test_grep "missing.pot" out
	)
'

test_expect_success "a later catalog edit still runs after attributes became unsafe" '
	mkdir later-unsafe &&
	(
		cd later-unsafe &&
		setup_tree &&
		oid=$(printf attr | git hash-object -w --stdin) &&
		git update-index --add --cacheinfo 120000,$oid,po/.gitattributes &&
		git commit -s -m "l10n: attributes" &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		git add po/fr.po &&
		git commit -s -m "l10n: catalog" &&
		check_range 1 &&
		test_grep "tree.mode-invalid .*po/.gitattributes" out &&
		test_grep "ERROR .*fr.po@.*missing .*msgstr" out
	)
'

test_expect_success "root attribute errors do not hide independent PO errors or admit symlinks" '
	mkdir mixed &&
	(
		cd mixed &&
		setup_tree &&
		echo "unused text" >.gitattributes &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		git add .gitattributes po/fr.po &&
		oid=$(printf bad | git hash-object -w --stdin) &&
		git update-index --add --cacheinfo 120000,$oid,po/de.po &&
		git commit -s -m "l10n: mixed" &&
		check_range 1 &&
		test_grep "ERROR: tree.path-denied .*\\.gitattributes" out &&
		test_grep "ERROR .*fr.po@.*missing .*msgstr" out &&
		test_grep "tree.mode-invalid .*de.po" out &&
		test_grep ! "de.po@" out &&
		test_grep ! "unsupported filter" out
	)
'

test_done
