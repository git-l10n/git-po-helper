#!/bin/sh

test_description="check-commits tree policy for complete two-dot ranges"

. ./lib/test-lib.sh

setup_tree () {
	git init "$@" &&
	mkdir po &&
	printf "%s\n" "*.po filter=gettext-no-location" "it.po -filter" "ko.po -filter" >po/.gitattributes &&
	cat >po/fr.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: fr\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"

	msgid "hello"
	msgstr "bonjour"
	EOF
	sed "s/Language: fr/Language: it/" po/fr.po >po/it.po &&
	sed "s/Language: fr/Language: ko/" po/fr.po >po/ko.po &&
	git add po &&
	git commit -m base &&
	git tag base
}

check_range () {
	expected=$1 &&
	shift &&
	base=$(git rev-parse base) &&
	head=$(git rev-parse HEAD) &&
	test_expect_code "$expected" git-po-helper check-commits --pot-file=no --github-action-event=pull_request_target "$@" -- "$base..$head" >out 2>&1
}

save_tree () {
	git add -A po &&
	git commit -s -m "l10n: update"
}

test_expect_success "valid PO succeeds without touching legacy filters" '
	mkdir valid &&
	(
		cd valid &&
		setup_tree &&
		sed "s/Language: fr/Language: zh_CN/" po/fr.po >po/zh_CN.po &&
		save_tree &&
		check_range 0 &&
		test_grep "zh_CN.po@" out &&
		test_grep ! "tree.path-denied" out &&
		test_grep "1 of 1 commits checked" out
	)
'

test_expect_success "legacy PO must restore its filter in the editing commit" '
	mkdir legacy &&
	(
		cd legacy &&
		setup_tree &&
		echo >>po/it.po &&
		save_tree &&
		bad=$(git rev-parse HEAD) &&
		echo "po/it.po filter=gettext-no-location" >.git/info/attributes &&
		check_range 1 &&
		test_grep "tree.path-denied history $bad .*it.po.*unsupported filter" out &&
		test_grep "it.po@" out &&
		echo "it.po filter=gettext-no-location" >>po/.gitattributes &&
		save_tree &&
		check_range 1 &&
		test_grep "tree.path-denied history $bad .*it.po" out &&
		test_grep ! "tree.path-denied final" out &&
		test_grep "tree.review-required .*gitattributes" out
	)
'

test_expect_success "same-commit restoration allows content checks and still needs review" '
	mkdir restored &&
	(
		cd restored &&
		setup_tree &&
		echo >>po/it.po &&
		echo "it.po filter=gettext-no-location" >>po/.gitattributes &&
		save_tree &&
		check_range 0 &&
		test_grep "it.po@" out &&
		test_grep "WARNING: tree.review-required .*gitattributes" out &&
		test_grep ! "tree.path-denied" out &&
		echo >>po/ko.po &&
		git add po &&
		git commit --amend --no-edit &&
		check_range 1 &&
		test_grep "tree.path-denied .*ko.po" out &&
		test_grep ! "tree.path-denied .*it.po" out
	)
'

test_expect_success "attribute-only changes recheck unchanged content and effective overrides" '
	mkdir attributes &&
	(
		cd attributes &&
		setup_tree &&
		echo "fr.po filter=gettext-no-line-number" >>po/.gitattributes &&
		save_tree &&
		check_range 1 &&
		test_grep "tree.filter .*fr.po.*gettext-no-line-number" out &&
		test_grep "Git filter mismatch for po/fr.po" out &&
		test_grep ! "unsupported filter" out &&
		check_range 0 --report-file-locations=warn &&
		test_grep "WARNING .*Git filter mismatch for po/fr.po" out &&
		check_range 0 --report-file-locations=none &&
		test_grep ! "ERROR .*Git filter mismatch" out &&
		check_range 0 --no-check-filter &&
		test_grep ! "Git filter mismatch" out &&
		echo "fr.po filter=other" >>po/.gitattributes &&
		save_tree &&
		check_range 1 &&
		test_grep "tree.path-denied .*fr.po.*other" out &&
		check_range 0 --report-file-locations=warn &&
		test_grep "WARNING .*Git filter mismatch for po/fr.po" out &&
		check_range 0 --no-check-filter &&
		test_grep ! "tree.filter" out
	)
'

test_expect_success "restored content follows the attribute-only reporting policy at the tip" '
	mkdir restored-filter &&
	(
		cd restored-filter &&
		setup_tree &&
		echo >>po/fr.po &&
		save_tree &&
		git checkout base -- po/fr.po &&
		save_tree &&
		echo "fr.po -filter" >>po/.gitattributes &&
		save_tree &&
		check_range 1 &&
		test_grep "unsupported filter" out &&
		for mode in warn none
		do
			check_range 0 --report-file-locations=$mode &&
			test_grep "Git filter mismatch for po/fr.po" out &&
			test_grep ! "tree.path-denied" out || return 1
		done
	)
'

test_expect_success "an empty filter value is independent of local attributes" '
	mkdir empty-filter &&
	(
		cd empty-filter &&
		setup_tree &&
		echo "fr.po filter=" >>po/.gitattributes &&
		save_tree &&
		echo "po/fr.po filter=gettext-no-location" >.git/info/attributes &&
		check_range 0 --report-file-locations=warn &&
		test_grep "WARNING .*Git filter mismatch for po/fr.po" out &&
		test_grep "Found: \"\"" out
	)
'

test_expect_success "invalid types and mode-only changes never reach catalog checks" '
	mkdir types &&
	(
		cd types &&
		setup_tree &&
		git update-index --chmod=+x po/fr.po &&
		oid=$(printf bad | git hash-object -w --stdin) &&
		git update-index --add --cacheinfo 120000,$oid,po/de.po &&
		git update-index --add --cacheinfo 160000,$(git rev-parse HEAD),po/es.po &&
		git commit -s -m "l10n: update" &&
		check_range 1 &&
		test_grep "tree.mode-invalid .*fr.po.*100644 -> 100755" out &&
		test_grep "tree.mode-invalid .*de.po.*120000" out &&
		test_grep "tree.mode-invalid .*es.po.*160000" out &&
		test_grep ! "po@" out &&
		test_grep ! "Syntax check" out
	)
'

test_expect_success "a valid historical PO replaced by a symlink is excluded from final POT reads" '
	mkdir replaced &&
	(
		cd replaced &&
		setup_tree &&
		echo >>po/fr.po &&
		save_tree &&
		oid=$(printf forbidden | git hash-object -w --stdin) &&
		git update-index --cacheinfo 120000,$oid,po/fr.po &&
		git commit -s -m "l10n: replace" &&
		base=$(git rev-parse base) &&
		head=$(git rev-parse HEAD) &&
		test_expect_code 1 git po-helper check-commits --pot-file=missing.pot --github-action-event=pull_request_target -- "$base..$head" >out 2>&1 &&
		test_grep "tree.mode-invalid final .*fr.po" out &&
		test_grep ! "missing.pot" out
	)
'

test_expect_success "moves warn on both endpoints but directory replacements fail" '
	mkdir move &&
	(
		cd move &&
		setup_tree &&
		mkdir po/nested &&
		git mv po/fr.po po/nested/fr.po &&
		save_tree &&
		check_range 0 &&
		test_grep "tree.move .*po/fr.po.*po/nested/fr.po" out &&
		test_grep "tree.review-required .*po/fr.po" out &&
		test_grep "WARNING: tree.review-required .*po/nested/fr.po" out &&
		mkdir po/fr.po &&
		echo text >po/fr.po/file &&
		save_tree &&
		check_range 1 &&
		test_grep "tree.mode-invalid final .*po/fr.po.*040000" out &&
		test_grep "WARNING: tree.review-required .*po/fr.po/file" out
	)
'

test_expect_success "restoring a catalog cannot hide a directory replacement" '
	mkdir restored-directory &&
	(
		cd restored-directory &&
		setup_tree &&
		git rm po/fr.po &&
		mkdir po/fr.po &&
		echo text >po/fr.po/file &&
		save_tree &&
		bad=$(git rev-parse HEAD) &&
		git rm -r po/fr.po &&
		git checkout base -- po/fr.po &&
		save_tree &&
		check_range 1 --no-check-filter &&
		test_grep "tree.mode-invalid history $bad .*po/fr.po.*040000" out &&
		test_grep "0 final paths" out
	)
'

test_expect_success "nested PO files skip project, locale and template checks" '
	mkdir nested-po &&
	(
		cd nested-po &&
		setup_tree &&
		mkdir po/sub &&
		sed "s/Version: Git/Version: Example/" po/fr.po >po/sub/example.po &&
		echo "sub/example.po -filter" >>po/.gitattributes &&
		save_tree &&
		check_range 0 --pot-file=missing.pot --no-go-format-check &&
		check_range 0 --pot-file=missing.pot --no-go-format-check=false &&
		check_range 0 --pot-file=missing.pot &&
		test_grep "WARNING .*Files requiring review.*tree.review-required" out &&
		test_grep "| .*po/sub/example.po.* |  *1 | Yes" out &&
		test_grep "po/sub/example.po@.*translated message" out &&
		echo "msgid \"unfinished\"" >po/sub/example.po &&
		save_tree &&
		check_range 1 --no-check-filter --no-go-format-check=true &&
		test_grep "po/sub/example.po@.*missing .*msgstr" out &&
		check_range 1 --no-check-filter &&
		test_grep "po/sub/example.po@.*missing .*msgstr" out &&
		test_grep ! "Locale name" out
	)
'

test_expect_success "deletion and restoration retain the history review" '
	mkdir delete &&
	(
		cd delete &&
		setup_tree &&
		git rm po/fr.po &&
		save_tree &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required final .*fr.po" out &&
		git checkout base -- po/fr.po &&
		save_tree &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required history .*fr.po" out &&
		test_grep "0 final paths" out
	)
'

test_expect_success "ordinary file additions, edits and deletions only warn" '
	mkdir ordinary &&
	(
		cd ordinary &&
		setup_tree &&
		echo initial >po/meson.build &&
		save_tree &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required final .*po/meson.build" out &&
		echo updated >po/meson.build &&
		save_tree &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required history $head .*po/meson.build" out &&
		git tag -f base &&
		git rm po/meson.build &&
		save_tree &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required final .*po/meson.build" out
	)
'

test_expect_success "workflow changes with a ci subject warn in a full CI range" '
	mkdir workflow &&
	(
		cd workflow &&
		setup_tree &&
		mkdir -p .github/workflows &&
		echo change >.github/workflows/l10n.yml &&
		git add .github &&
		git commit -s -m "ci: maintain workflow" &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required .*l10n.yml" out &&
		env -u GITHUB_EVENT_NAME git po-helper check-commits --pot-file=no -- "$base..$head" >out 2>&1 &&
		test_grep "WARNING: tree.review-required .*l10n.yml" out &&
		test_grep "Range coverage:" out &&
		for event in push pull_request
		do
			git po-helper check-commits --pot-file=no --github-action-event="$event" -- "$base..$head" >out 2>&1 &&
			test_grep "WARNING: tree.review-required .*l10n.yml" out &&
			test_grep "Range coverage:" out || exit 1
		done &&
		git po-helper check-commits --pot-file=no --github-action-event=pull_request_target -- base..HEAD
	)
'

test_expect_success "partial clone fetches only approved PO content" '
	mkdir source &&
	(
		cd source &&
		setup_tree &&
		git config uploadpack.allowFilter true &&
		git config uploadpack.allowAnySHA1InWant true &&
		echo >>po/fr.po &&
		mkdir po/sub &&
		sed "s/bonjour/hallo/" po/fr.po >po/sub/de.po &&
		echo unrelated >po/sub/README &&
		save_tree
	) &&
	git clone --bare --filter=blob:none "file://$PWD/source" partial.git &&
	(
		cd partial.git &&
		nested=$(git rev-parse HEAD:po/sub/de.po) &&
		unrelated=$(git rev-parse HEAD:po/sub/README) &&
		check_range 0 &&
		test_grep "WARNING: tree.review-required .*sub/de.po" out &&
		test_grep "fr.po@" out &&
		git rev-list --objects --missing=print HEAD >object-list &&
		test_grep ! "?$nested" object-list &&
		test_grep "?$unrelated" object-list
	)
'

if git init --object-format=sha256 probe >/dev/null 2>&1
then
	test_expect_success "SHA-256 PR checks use full object IDs" '
		mkdir sha256 &&
		(
			cd sha256 &&
			setup_tree --object-format=sha256 &&
			echo >>po/fr.po &&
			save_tree &&
			check_range 0 &&
			test_grep "fr.po@" out
		)
	'
fi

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

test_expect_success "local branch, default upstream and annotated tag ranges use tree policy" '
	mkdir local-range &&
	(
		cd local-range &&
		setup_tree &&
		git branch -M main &&
		git branch upstream &&
		git switch -c topic &&
		git branch --set-upstream-to=upstream &&
		echo >>po/fr.po &&
		save_tree &&
		git tag -a -m annotated tip &&
		env -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no main..HEAD >out 2>&1 &&
		test_grep "Range coverage:" out &&
		test_grep "1 of 1 commits checked" out &&
		env -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no >out 2>&1 &&
		test_grep "Range coverage:" out &&
		base=$(git rev-parse base) &&
		head=$(git rev-parse HEAD) &&
		short=$(git rev-parse --short=8 HEAD) &&
		env -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no "base..tip" >out 2>&1 &&
		test_grep "Range coverage:" out &&
		env -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no "$base..$short" >out 2>&1 &&
		test_grep "Range coverage:" out &&
		env -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no -- -1 HEAD >out 2>&1 &&
		test_grep ! "Range coverage:" out &&
		env -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no main..HEAD -- po/fr.po >out 2>&1 &&
		test_grep ! "Range coverage:" out
	)
'

test_expect_success "outside changes alone fail locally and in complete CI ranges" '
	mkdir outside-only &&
	(
		cd outside-only &&
		setup_tree &&
		echo unrelated >Makefile &&
		git add Makefile &&
		git commit -s -m "l10n: update" &&
		check_range 1 &&
		test_grep "tree.path-denied history .*Makefile" out &&
		test_grep "tree.path-denied final .*Makefile" out &&
		test_expect_code 1 env -u GITHUB_ACTIONS -u GITHUB_EVENT_NAME git-po-helper check-commits --pot-file=no base..HEAD >out 2>&1 &&
		test_grep "tree.path-denied .*Makefile" out
	)
'

test_expect_success "check-po and check-commits strip only one .po suffix" '
	mkdir double-suffix &&
	(
		cd double-suffix &&
		setup_tree &&
		git-po-helper check-po --pot-file=no po/fr.po &&
		cp po/fr.po po/fr.po.po &&
		save_tree &&
		for target in po/fr.po.po po
		do
			test_expect_code 1 git-po-helper check-po --pot-file=no --no-check-filter "$target" >out 2>&1 &&
			test_grep "fr.po.po.*invalid language code for \"fr.po\"" out || return 1
		done &&
		check_range 1 &&
		test_grep "fr.po.po@.*invalid language code for \"fr.po\"" out
	)
'

test_expect_success "invalid locales retain syntax, locale and final template diagnostics" '
	mkdir invalid-locale &&
	(
		cd invalid-locale &&
		setup_tree &&
		cp po/fr.po po/zh_cn.po &&
		save_tree &&
		check_range 1 &&
		test_grep "zh_cn.po@.*should be .*CN" out &&
		test_grep ! "tree.review-required .*zh_cn.po" out &&
		test_expect_code 2 git-po-helper check-commits --pot-file=missing.pot base..HEAD >out 2>&1 &&
		test_grep "missing.pot" out &&
		echo "msgid \"unfinished\"" >po/zh_cn.po &&
		save_tree &&
		check_range 1 &&
		test_grep "zh_cn.po@.*missing .*msgstr" out &&
		test_grep "zh_cn.po@.*should be .*CN" out
	)
'

test_expect_success "unsafe attributes inherited from the base cannot hide location errors" '
	mkdir inherited-attrs &&
	(
		cd inherited-attrs &&
		setup_tree &&
		git update-index --chmod=+x po/.gitattributes &&
		git commit -s -m "l10n: attributes" &&
		git tag -f base &&
		sed "/^msgid \"hello\"/i\\
#: source.c:42
" po/fr.po >numbered &&
		mv numbered po/fr.po &&
		git add po/fr.po &&
		git commit -s -m "l10n: translate" &&
		check_range 1 &&
		test_grep "fr.po.*cannot verify filter" out &&
		test_grep "location comment contains line number" out &&
		check_range 0 --no-check-filter &&
		test_grep ! "cannot verify filter" out &&
		test_grep ! "location comment contains line number" out
	)
'

test_expect_success "revision searches select the same range and tree checks as explicit commits" '
	mkdir searches &&
	(
		cd searches &&
		setup_tree &&
		echo >>po/it.po &&
		save_tree &&
		base=$(git rev-parse base) &&
		head=$(git rev-parse HEAD) &&
		git commit --allow-empty -s -m "l10n: later" &&
		for range in "base..:/update" "base..HEAD^{/l10n..update}" \
			"base..:/l10n...pdate" ":/base..$head"
		do
			test_expect_code 1 git-po-helper check-commits --pot-file=no "$range" >out 2>&1 &&
			test_grep "Range history: $base\.\.$head" out &&
			test_grep "tree.path-denied history $head .*it.po.*unsupported filter" out &&
			test_grep "1 of 1 commits checked" out || return 1
		done
	)
'

test_expect_success "omitted endpoints use HEAD and revision searches retain Git semantics" '
	mkdir shorthand &&
	(
		cd shorthand &&
		setup_tree &&
		echo >>po/it.po &&
		save_tree &&
		git tag edited &&
		for range in HEAD~..HEAD HEAD~..
		do
			test_expect_code 1 git-po-helper check-commits --pot-file=no "$range" >out 2>&1 &&
			test_grep "tree.path-denied .*it.po.*unsupported filter" out || return 1
		done &&
		git switch --detach base &&
		test_expect_code 1 git-po-helper check-commits --pot-file=no ..edited >out 2>&1 &&
		test_grep "tree.path-denied .*it.po.*unsupported filter" out &&
		test_expect_code 1 git-po-helper check-commits --pot-file=no "edited^{/l10n..update}" >out 2>&1 &&
		test_grep "it.po@" out &&
		test_grep ! "Range coverage" out
	)
'

test_expect_success "generic PR policy preserves non-Git projects and range coverage" '
	mkdir gitk &&
	(
		cd gitk &&
		setup_tree &&
		sed "s/Version: Git/Version: Gitk/" po/fr.po >changed &&
		mv changed po/fr.po &&
		save_tree &&
		cp po/fr.po gitk.pot &&
		for event in pull_request pull_request_target
		do
			test_expect_code 1 env GITHUB_EVENT_NAME="$event" git-po-helper check-commits --pot-file=no base..HEAD >out 2>&1 &&
			test_grep "expected Git in Project-Id-Version" out &&
			GITHUB_EVENT_NAME="$event" git-po-helper check-commits --policy=generic --pot-file=gitk.pot base..HEAD >out 2>&1 &&
			test_grep "1 of 1 commits checked" out &&
			test_grep ! "expected Git" out &&
			GITHUB_EVENT_NAME="$event" git-po-helper check-commits --policy=generic --pot-file=no base..HEAD || exit 1
		done &&
		test_expect_code 2 git-po-helper check-commits --policy=unknown base..HEAD
	)
'

test_expect_success "PR policy checks the project even with POT disabled or a path filter" '
	mkdir project &&
	(
	cd project &&
	setup_tree &&
	sed "s/Version: Git/Version: Other/" po/fr.po >changed &&
	mv changed po/fr.po &&
	save_tree &&
	git clone --bare . ../project.git &&
	(
	cd ../project.git &&
	for event in pull_request pull_request_target
	do
	test_expect_code 1 git-po-helper check-commits --github-action-event="$event" --pot-file=no base..HEAD >out 2>&1 &&
	test_grep "expected Git in Project-Id-Version" out &&
	test_grep "POT comparison and dependent checks disabled" out &&
	test_expect_code 1 git-po-helper check-commits --github-action-event="$event" --pot-file=false HEAD -- po/fr.po >out 2>&1 &&
	test_grep "expected Git in Project-Id-Version" out || exit 1
	done &&
	git-po-helper check-commits --policy=generic --github-action-event=push base..HEAD &&
	env -u GITHUB_EVENT_NAME git-po-helper check-commits --policy=generic base..HEAD
	) &&
	git checkout base -- po/fr.po &&
	save_tree &&
	check_range 1 &&
	test_grep "expected Git in Project-Id-Version" out &&
	test_grep ! "final .*expected Git" out
	)
'

test_expect_success "PR snapshot reports project and coverage failures together" '
	mkdir snapshot &&
	(
	cd snapshot &&
	setup_tree &&
	sed "s/Language: fr/Language: de/;s/Version: Git/Version: Gitk/" po/fr.po >po/de.po &&
	sed "s/Language: fr/Language: es/" po/fr.po >po/es.po &&
	save_tree &&
	cp po/fr.po local.pot &&
	printf "\nmsgid \"more\"\nmsgstr \"\"\n" >>local.pot &&
	check_range 1 -v --pot-file=local.pot &&
	test_grep "expected Git in Project-Id-Version" out &&
	test $(grep -c "new string(s) in POT" out) -eq 2 &&
	test $(grep -c "SHA-256 " out) -eq 2 &&
	test $(sed -n "s/.*SHA-256 //p" out | sort -u | wc -l) -eq 1 &&
	check_range 2 --pot-file=missing.pot &&
	test_grep "expected Git in Project-Id-Version" out &&
	test_grep "de.po@.*missing.pot" out &&
	test_grep "es.po@.*missing.pot" out
	)
'

test_expect_success "body edits expose an inherited language mismatch once before repair" '
	mkdir language &&
	(
	cd language &&
	setup_tree &&
	cp po/fr.po po/pt_PT.po &&
	cp po/fr.po po/invalid_locale_name.po &&
	save_tree &&
	git update-index --chmod=+x po/pt_PT.po &&
	git commit -s -m "l10n: mode only" &&
	git-po-helper check-commits --github-action-event=push --pot-file=no -- -1 HEAD >out 2>&1 &&
	test_grep ! "header.locale-mismatch" out &&
	echo broken >broken.pot &&
	test_expect_code 2 git-po-helper check-commits --github-action-event=push --pot-file=broken.pot -- -1 HEAD >out 2>&1 &&
	test_grep "broken.pot" out &&
	git update-index --chmod=+x po/invalid_locale_name.po &&
	git commit -s -m "l10n: change mode of invalid locale" &&
	test_expect_code 1 git-po-helper check-commits --github-action-event=push --pot-file=no -- -1 HEAD >out 2>&1 &&
	test_grep "Locale name" out &&
	git update-index --chmod=-x po/pt_PT.po po/invalid_locale_name.po &&
	git commit -s -m "l10n: restore mode" &&
	start=$(git rev-parse HEAD) &&
	sed "s/bonjour/ola/" po/pt_PT.po >edit && mv edit po/pt_PT.po &&
	save_tree &&
	sed "s/Language: fr/Language: pt-PT/" po/pt_PT.po >edit && mv edit po/pt_PT.po &&
	save_tree &&
	for event in push pull_request pull_request_target
	do
		test_expect_code 1 git-po-helper check-commits --policy=auto --github-action-event="$event" --pot-file=no "$start..HEAD" >out 2>&1 &&
		test $(grep -c "ERROR .*po/pt_PT.po@.*header.locale-mismatch" out) -eq 1 || exit 1
	done
	)
'

test_expect_success "standalone POT checks use committed docs across history and bare merge tips" '
	mkdir pot &&
	(
	cd pot &&
	setup_tree &&
	cat >po/test.pot <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Gitk\n"
	"Content-Type: text/plain; charset=CHARSET\n"

	msgid "core.oldname core.newname"
	msgstr ""
	EOF
	save_tree &&
	check_range 2 &&
	test_grep "expected Git in Project-Id-Version" out &&
	check_range 0 --policy=generic &&
	mkdir -p Documentation/config &&
	echo "core.oldName::" >Documentation/config/core.txt &&
	git add Documentation &&
	git rm --cached po/test.pot &&
	git commit -m docs &&
	git tag -f base &&
	mkdir po/nested &&
	cp po/test.pot po/nested/ignored.pot &&
	save_tree &&
	test_expect_code 1 git-po-helper check-commits --pot-file=no -- -1 HEAD >out 2>&1 &&
	test_grep "expected Git in Project-Id-Version" out &&
	test_grep "should use .*core.oldName" out &&
	test_grep ! "ignored.pot@" out &&
	git-po-helper check-commits --policy=generic --pot-file=no -- -1 HEAD &&
	check_range 1 --pot-file=missing.pot &&
	test $(grep -c "expected Git in Project-Id-Version" out) -eq 1 &&
	git rm Documentation/config/core.txt &&
	mkdir -p Documentation/config &&
	echo "core.newName::" >Documentation/config/core.adoc &&
	echo >>po/test.pot &&
	git add Documentation po &&
	git commit -s -m "l10n: change config" &&
	git branch topic &&
	git checkout -b other base &&
	git commit --allow-empty -s -m "l10n: other" &&
	git merge -m "Merge topic" topic &&
	test_expect_code 1 git-po-helper check-commits --pot-file=no -- -1 HEAD >out 2>&1 &&
	test $(grep -c "should use .*core.newName" out) -eq 1 &&
	test $(grep -c "expected Git in Project-Id-Version" out) -eq 1 &&
	git clone --bare . bare &&
	cd bare &&
	check_range 1 &&
	test $(grep -c "should use .*core.oldName" out) -eq 1 &&
	test $(grep -c "should use .*core.newName" out) -eq 2 &&
	test $(grep -c "expected Git in Project-Id-Version" out) -eq 3 &&
	cd .. &&
	git tag -f base &&
	sed "s/Gitk/Git/;s/core.newname/core.newName/" po/test.pot >fixed &&
	mv fixed po/test.pot &&
	save_tree &&
	check_range 0 --pot-file=missing.pot
	)
'

test_expect_success "bare history preserves wrong locale after a merge and a repair" '
	mkdir inherited &&
	(
	cd inherited &&
	setup_tree &&
	git checkout -b topic &&
	git mv po/fr.po po/pt_PT.po &&
	save_tree &&
	git checkout -b other base &&
	git commit --allow-empty -s -m "l10n: other" &&
	git merge --log -m "Merge topic" topic &&
	git tag inherited &&
	merge=$(git rev-parse --short HEAD) &&
	wrong=$(git rev-parse --short topic) &&
	cp po/pt_PT.po local.pot &&
	sed "s/Language: fr/Language: pt-PT/" local.pot >po/pt_PT.po &&
	save_tree &&
	git clone --bare . bare &&
	cd bare &&
	git show-ref --head >../before &&
	for disabled in true false
	do
		opts="check-commits --github-action-event=pull_request --no-go-format-check=$disabled" &&
		test_expect_code 1 git-po-helper $opts --pot-file=no base..topic >out 2>&1 &&
		test $(grep -c "po/pt_PT.po@.*header.locale-mismatch" out) -eq 1 &&
		test_expect_code 2 git-po-helper $opts --pot-file=missing.pot base..inherited >out 2>&1 &&
		test_grep "missing.pot" out &&
		test_grep "po/pt_PT.po@$merge.*header.locale-mismatch" out &&
		test_expect_code 1 git-po-helper $opts --pot-file=../local.pot base..inherited >out 2>&1 &&
		test $(grep -c "po/pt_PT.po@$merge.*header.locale-mismatch" out) -eq 1 &&
		git-po-helper $opts --pot-file=../local.pot inherited..HEAD >out 2>&1 &&
		test_grep ! "header.locale-mismatch" out &&
		test_expect_code 1 git-po-helper $opts --pot-file=../local.pot base..HEAD >out 2>&1 &&
		test $(grep -c "po/pt_PT.po@$wrong.*header.locale-mismatch" out) -eq 1 || exit 1
	done &&
	git show-ref --head >../after &&
	test_cmp ../before ../after &&
	test_path_is_missing index &&
	test_path_is_missing po
	)
'

test_expect_success "wrong or missing project cannot suppress Git checks in either command" '
	mkdir declarations &&
	(
	cd declarations &&
	setup_tree &&
	cp po/fr.po local.pot &&
	printf "\nmsgid \"more\"\nmsgstr \"\"\n" >>local.pot &&
	for edit in "s/Version: Git/Version: Gitk/" "/Project-Id-Version/d"
	do
		sed "$edit" po/fr.po >changed &&
		mv changed po/fr.po &&
		save_tree &&
		for command in check-po check-commits
		do
			case $command in
			check-po) target=po/fr.po ;;
			check-commits) target=HEAD^..HEAD ;;
			esac &&
			test_expect_code 1 git-po-helper "$command" --pot-file=local.pot "$target" >out 2>&1 &&
			test $(grep -c "header.project" out) -eq 1 &&
			test_grep "new string(s) in POT" out || exit 1
		done
	done
	)
'

test_expect_success "single merge checks inherited PO headers without attributing the edit to the merge" '
	mkdir merge-header &&
	(
		cd merge-header &&
		setup_tree &&
		git checkout -b topic &&
		sed "s/Language: fr/Language: de/" po/fr.po >changed &&
		mv changed po/fr.po &&
		save_tree &&
		git checkout -b other base &&
		git commit --allow-empty -s -m "l10n: other" &&
		git merge --log -m "Merge topic" topic &&
		merge=$(git rev-parse --short HEAD) &&
		wrong=$(git rev-parse --short topic) &&
		git clone --bare . bare &&
		for repo in . bare
		do
			(
				cd "$repo" &&
				for disabled in false true
				do
					opts="check-commits --pot-file=no --no-check-filter --no-go-format-check=$disabled" &&
					test_expect_code 1 git-po-helper $opts -- -1 HEAD >out 2>&1 &&
					test $(grep -c "po/fr.po@$merge.*header.locale-mismatch" out) -eq 1 &&
					git-po-helper $opts --policy=generic -- -1 HEAD >out 2>&1 &&
					test_grep ! "header.locale-mismatch" out &&
					test_expect_code 1 git-po-helper $opts base..HEAD >out 2>&1 &&
					test $(grep -c "po/fr.po@$merge.*header.locale-mismatch" out) -eq 1 &&
					test $(grep -c "po/fr.po@$wrong.*header.locale-mismatch" out) -eq 1 || exit 1
				done
			) || exit 1
		done &&
		chmod +x po/fr.po &&
		git update-index --chmod=+x po/fr.po &&
		git commit -s -m "l10n: executable" &&
		git checkout -b mode &&
		chmod -x po/fr.po &&
		git update-index --chmod=-x po/fr.po &&
		git commit -s -m "l10n: mode only" &&
		# The merge changes content relative to base. Its other parent
		# either differs only in mode or just restored the regular mode.
		for parent in mode^ mode
		do
			mixed=$(git commit-tree mode^{tree} -p base -p "$parent" -m "Merge topic" -m "Take translation.") &&
			short=$(git rev-parse --short "$mixed") &&
			case "$parent" in
			mode^) limit=-1 ;;
			mode) limit=-2 ;;
			esac &&
			test_expect_code 1 git-po-helper check-commits --pot-file=no --no-check-filter -- "$limit" "$mixed" ^base >out 2>&1 &&
			test $(grep -c "po/fr.po@$short.*header.locale-mismatch" out) -eq 1 || exit 1
		done &&
		git checkout other &&
		git merge --log --no-ff -m "Merge mode" mode &&
		git-po-helper check-commits --pot-file=no --no-check-filter -- -1 HEAD >out 2>&1 &&
		test_grep ! "header.locale-mismatch" out &&
		git checkout -b repair &&
		git checkout base -- po/fr.po &&
		save_tree &&
		git checkout other &&
		git merge --log --no-ff -m "Merge repair" repair &&
		git-po-helper check-commits --pot-file=no --no-check-filter -- -1 HEAD >out 2>&1 &&
		test_grep ! "header.locale-mismatch" out
	)
'

test_done
