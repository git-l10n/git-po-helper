#!/bin/sh

test_description="check-commits tree policy for complete two-dot ranges"

. ./lib/test-lib.sh

. "$TEST_DIRECTORY/lib/lib-tree-policy.sh"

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
		test_grep "^po/sub/example.po  *1  *Yes" out &&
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

test_done
