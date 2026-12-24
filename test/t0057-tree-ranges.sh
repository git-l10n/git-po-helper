#!/bin/sh

test_description="tree policy across ranges and merges"

. ./lib/test-lib.sh

. "$TEST_DIRECTORY/lib/lib-tree-policy.sh"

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
