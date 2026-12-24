#!/bin/sh

test_description="workflow paths, pathspecs and merges"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"
POT_NO="--pot-file=no"

workflow=.github/workflows/l10n.yml

test_expect_success "workflow-only root and ordinary commits accept ci or l10n" '
	git init workflows &&
	(
		cd workflows &&
		mkdir -p .github/workflows &&
		echo root >"$workflow" &&
		git add "$workflow" &&
		git commit -s -m "ci: add workflow" &&
		git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep ! -E "Changes outside po/|Commit subject|msgfmt|break because" report &&
		echo unrelated >outside &&
		git add outside &&
		git commit --amend --no-edit &&
		test_expect_code 1 env GITHUB_ACTIONS=false GITHUB_EVENT_NAME= git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep "does not have prefix" report &&
		test_grep "Changes outside po/" report &&
		git rm "$workflow" &&
		git commit -s -m "ci: drop workflow" &&
		mkdir -p .github/workflows &&
		echo added >"$workflow" &&
		git add "$workflow" &&
		git commit -s -m "ci: report passing l10n checks in PR comments" &&
		echo modified >>"$workflow" &&
		git commit -as -m "l10n: adjust workflow" &&
		git $HELPER check-commits $POT_NO HEAD~3..HEAD >report &&
		test_grep "3 passed" report &&
		test_grep "tree.review-required .*l10n.yml" report &&
		test_grep ! -E "Changes outside po/|Commit subject|msgfmt|break because" report &&
		for mode in "" -q -qq
		do
			git commit --amend -s -m "fix: wrong prefix" &&
			test_expect_code 1 git $HELPER check-commits $mode $POT_NO HEAD^..HEAD >report &&
			test_grep "ERROR .*commit .*fix: wrong.*ci:.*l10n:.*space" report &&
			test_grep "Example: ci: adjust checks" report || return 1
		done &&
		git commit --amend -m "ci: no sign-off." &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "no s-o-b" report &&
		test_grep "end with period" report &&
		test_grep ! "prefix" report
	)
'

test_expect_success "workflow prefix is local to each commit and excludes mixed changes" '
	(
		cd workflows &&
		git commit --amend -s -m "ci: first" &&
		mkdir po &&
		test -f po/.gitattributes || echo "*.po filter=gettext-no-location" >po/.gitattributes &&
		cat >po/zh_CN.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Project-Id-Version: Git\n"
		"Language: zh_CN\n"
		"Content-Transfer-Encoding: 8bit\n"
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "hello"
		msgstr "hello"
		EOF
		git add po &&
		git commit -s -m "ci: translation" &&
		echo last >>"$workflow" &&
		git commit -as -m "ci: last" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD~3..HEAD >report &&
		test_grep "2 passed, 1 failed" report &&
		test_grep "commit $(git rev-parse HEAD^ | cut -c1-7): subject .*does not have prefix" report &&
		git reset --soft HEAD^ &&
		git restore --staged "$workflow" &&
		git commit --amend -s -m "l10n: translation" &&
		git commit -as -m "ci: last" &&
		git $HELPER check-commits $POT_NO HEAD~3..HEAD &&
		for file in po/README.md po/zh_CN.po
		do
			echo >>"$file" &&
			echo next >>"$workflow" &&
			git add "$workflow" "$file" &&
			git commit -s -m "ci: mixed" &&
			test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
			test_grep "does not have prefix" report &&
			test_grep ! "Example: ci:" report &&
			git commit --amend -s -m "l10n: mixed" &&
			git $HELPER check-commits $POT_NO HEAD^..HEAD >report || return 1
		done &&
		test_grep "Syntax check with msgfmt" report
	)
'

test_expect_success "empty, merged and renamed workflow changes retain existing checks" '
	(
		cd workflows &&
		git commit --allow-empty -s -m "ci: empty" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "does not have prefix" report &&
		git switch -c topic &&
		echo topic >>"$workflow" &&
		git commit -as -m "ci: topic" &&
		git switch - &&
		git merge --no-ff -m "ci: merge" -m "Merge details" topic &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD ^HEAD^1 ^HEAD^2 >report &&
		test_grep "merge commit does not have prefix" report &&
		git mv "$workflow" .github/workflows/l10n.yaml &&
		git commit -s -m "ci: rename" &&
		test_expect_code 1 env -u GITHUB_ACTIONS -u GITHUB_EVENT_NAME git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "does not have prefix" report &&
			test_grep "tree.path-denied .*l10n.yaml" report &&
			test_grep "tree.review-required .*l10n.yml" report &&
		for event in push pull_request pull_request_target
		do
			test_expect_code 1 env GITHUB_ACTIONS=true GITHUB_EVENT_NAME=$event git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
			test_grep "tree.path-denied .*l10n.yaml" report &&
			test_grep "does not have prefix" report &&
			test_grep ! "Checking stopped" report &&
			test_grep ! "found changes beyond" report || return 1
		done
	)
'

test_expect_success "group outside paths safely without stopping a mixed commit" '
	(
		cd workflows &&
		odd=$(printf "line\nERROR fake\t\033") &&
		tab=$(printf "a\tb") &&
		literal="a\tb" &&
		quoted=$(printf "it\047s") &&
		touch "$quoted" "\$(example)" "$odd" "$tab" "$literal" &&
		echo >>po/zh_CN.po &&
		git --literal-pathspecs add "$quoted" "\$(example)" "$odd" "$tab" "$literal" po/zh_CN.po &&
		git commit -s -m "l10n: mixed paths" &&
		for event in push pull_request pull_request_target
		do
			test_expect_code 1 env GITHUB_ACTIONS=true GITHUB_EVENT_NAME=$event git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
			test_grep -F "\$(example)" report &&
			test_grep -F "tree.path-denied" report &&
			test_grep "it.s" report &&
			test_grep "tree.path-denied .*invalid path encoding or control character" report &&
			test_grep ! "found changes beyond" report &&
			test_grep ! "Impact: Checking stopped" report &&
			test_grep "checking commits: 0 passed, 1 failed" report || return 1
		done
	)
'

test_expect_success "pathspecs select commits before the limit and default to the upstream range" '
	git init paths &&
	(
		cd paths &&
		mkdir po &&
		echo base >po/README &&
		git add po/README &&
		git commit -s -m "l10n: base" &&
		git branch upstream &&
		git branch --set-upstream-to=upstream &&
		echo update >>po/README &&
		git commit -as -m "l10n: update" &&
		echo other >"po/other file" &&
		git add po &&
		git commit -s -m "l10n: other" &&
		git branch po/README &&
		MAX_COMMITS=1 git $HELPER check-commits $POT_NO -- po/README >report &&
		test_grep "checking commits: 1 passed" report &&
		test_grep ! "skipped" report &&
		git $HELPER check-commits $POT_NO upstream..HEAD -- po/README "po/other file" >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO upstream..HEAD -- po/missing >report &&
		test_grep "no commit checked" report &&
		git -C po $HELPER check-commits $POT_NO -- "R*" >report &&
		test_grep "checking commits: 1 passed" report &&
		git -C po $HELPER check-commits $POT_NO -- ":(top)po/other file" >report &&
		test_grep "checking commits: 1 passed" report
	)
'

test_expect_success "leading -- passes revision options and a second -- separates paths" '
	(
		cd paths &&
		git branch topic/base upstream &&
		git $HELPER check-commits $POT_NO -- -1 HEAD >report &&
		test_grep "checking commits: 1 passed" report &&
		git $HELPER check-commits $POT_NO -- --all >report &&
		test_grep "checking commits: 3 passed" report &&
		git $HELPER check-commits $POT_NO -- topic/base..HEAD >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO -- --all -- po/README >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO -- po/README -- >report &&
		test_grep "checking commits: 3 passed" report &&
		git $HELPER check-commits $POT_NO -- -- missing >report &&
		test_grep "no commit checked" report &&
		git $HELPER check-commits $POT_NO -- po/missing >report &&
		test_grep "no commit checked" report &&
		test_must_fail git $HELPER check-commits $POT_NO -- missing 2>err &&
		test_grep "missing" err
	)
'

test_expect_success "Cobra splits revisions and paths after parsing interspersed options" '
	(
		cd paths &&
		git $HELPER check-commits HEAD --force ^upstream $POT_NO -- po/README >report &&
		test_grep "checking commits: 1 passed" report &&
		git $HELPER check-commits upstream..HEAD $POT_NO -- >report &&
		test_grep "checking commits: 2 passed" report &&
		git $HELPER check-commits $POT_NO -- >report &&
		test_grep "checking commits: 2 passed" report
	)
'

test_expect_success "pathspecs preserve option-like names and zero prefixes" '
	(
		cd paths &&
		zeros=$(printf "%040d" 0) &&
		echo file >"po/$zeros..README" &&
		echo file >po/--force &&
		echo file >po/-- &&
		git add po &&
		git commit -s -m "l10n: unusual filenames" &&
		for file in "$zeros..README" --force --
		do
			git -C po $HELPER check-commits $POT_NO "$zeros..HEAD" -- "$file" >report &&
			test_grep "checking commits: 1 passed" report || return 1
		done
	)
'

test_expect_success "a path selects the whole commit including other PO files and outside paths" '
	(
		cd paths &&
		echo update >>po/README &&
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
		echo outside >outside &&
		git add po outside &&
		git commit -s -m "l10n: mixed" &&
		test_expect_code 1 git -C po $HELPER check-commits $POT_NO --no-check-filter HEAD^..HEAD -- README >report &&
		test_grep "found changes beyond" report &&
		test_grep " - outside" report &&
		test_grep "fr.po@" report &&
		test_grep "checking commits: 0 passed, 1 failed" report
	)
'

test_expect_success "restored PO files get the same POT check from a subdirectory" '
	git init restored &&
	(
		cd restored &&
		mkdir po &&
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
		git add po/fr.po &&
		git commit -s -m "l10n: add French translation" &&
		git rm po/fr.po &&
		git commit -s -m "l10n: remove French translation" &&
		git checkout HEAD^ -- po/fr.po &&
		git commit -s -m "l10n: restore French translation" &&
		echo invalid >bad.pot &&
		test_expect_code 2 git $HELPER check-commits --no-check-filter --pot-file="$PWD/bad.pot" HEAD~2..HEAD -- po/fr.po 2>root.err &&
		test_grep "failed to parse POT file" root.err &&
		test_expect_code 2 git -C po $HELPER check-commits --no-check-filter --pot-file="$PWD/bad.pot" HEAD~2..HEAD -- fr.po 2>sub.err &&
		test_grep "failed to parse POT file" sub.err
	)
'

test_expect_success "root checks PO content and unrelated paths together" '
	git init root-content &&
	(
		cd root-content &&
		mkdir po &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		echo outside >unrelated &&
		git add po unrelated &&
		git commit -s -m "l10n: root" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD >report &&
		test_grep "fr.po@" report &&
		test_grep " - unrelated$" report
	)
'

test_expect_success "merge checks novel content in history and inherited content only at the tip" '
	git init merge-content &&
	(
		cd merge-content &&
		echo "po/*.po filter=gettext-no-location" >.gitattributes &&
		git add .gitattributes &&
		git commit -m base &&
		common=$(git rev-parse HEAD) &&
		tree=$(git write-tree) &&
		p1=$(git commit-tree "$tree" -p "$common" -m "l10n: first") &&
		p2=$(git commit-tree "$tree" -p "$common" -m "l10n: second") &&
		mkdir po &&
		echo "msgid \"unfinished\"" >po/fr.po &&
		git add po &&
		changed=$(git write-tree) &&
		merge=$(git commit-tree "$changed" -p "$p1" -p "$p2" -m "Merge topic" -m "Resolve translation.") &&
		test_expect_code 1 git $HELPER check-commits $POT_NO -- -1 "$merge" >report &&
		test_grep "fr.po@" report &&
		test_expect_code 1 git $HELPER check-commits $POT_NO --github-action-event=pull_request_target -- "$common..$merge" >report &&
		test_grep "fr.po@" report &&
		sed -n "/Range final changes:/,\$p" report >final &&
		test_grep "Range final changes: $common..$merge" final &&
		test_grep ! "fr.po@" final &&
		p3=$(git commit-tree "$changed" -p "$common" -m "l10n: third") &&
		head=$(GIT_COMMITTER_DATE="946684800 +0000" git commit-tree "$changed" -p "$p1" -p "$p2" -p "$p3" -m "Merge topics" -m "Take third translation.") &&
		short=$(echo "$head" | cut -c1-7) &&
		test_expect_code 1 git $HELPER check-commits $POT_NO -- -1 "$head" >report &&
		test_grep "checking commits: 1 passed" report &&
		sed -n "1,/checking commits:/p" report >history &&
		test_grep ! "fr.po@" history &&
		test $(grep -c "po/fr.po@$short.*header.structure" report) -eq 1 &&
		test_grep "po/fr.po@$short.*missing .*msgstr" report &&
		git $HELPER check-commits $POT_NO --policy=generic -- -1 "$head" >report &&
		test_grep ! "fr.po@" report &&
		test_expect_code 1 git $HELPER check-commits $POT_NO --github-action-event=pull_request_target -- "$common..$head" >report &&
		sed -n "/Range final changes:/,\$p" report >final &&
		test_grep "fr.po@$short" final &&
		test_grep "4 of 4 commits checked, 1 final path" report
	)
'

test_expect_success "deleting TEAMS is a violation without reading the deleted file" '
	git init delete-teams &&
	(
		cd delete-teams &&
		mkdir po &&
		echo "Language:	fr" >po/TEAMS &&
		git add po &&
		git commit -s -m "l10n: teams" &&
		git rm po/TEAMS &&
		git commit -s -m "l10n: remove teams" &&
		test_expect_code 1 git $HELPER check-commits $POT_NO HEAD^..HEAD >report &&
		test_grep "cannot delete po/TEAMS" report &&
		test_grep ! "fail to checkout" report
	)
'

test_expect_success "merge checks inherited TEAMS once even when unchanged from first parent" '
	git init inherited-teams &&
	(
		cd inherited-teams &&
		git commit --allow-empty -m base &&
		base=$(git rev-parse HEAD) &&
		mkdir po &&
		printf "Language:\tzz (Existing)\nBadKey:\tmalformed\n" >po/TEAMS &&
		git add po &&
		git commit -s -m "l10n: existing team" &&
		tree=$(git rev-parse HEAD^{tree}) &&
		other=$(git commit-tree "$base^{tree}" -p "$base" -m other) &&
		third=$(git commit-tree "$base^{tree}" -p "$base" -m third) &&
		merge=$(git commit-tree "$tree" -p HEAD -p "$other" -p "$third" -m "Merge topics" -m "Keep current teams.") &&
		test_expect_code 1 git $HELPER check-commits $POT_NO "$merge^!" >report &&
		grep "bad syntax at po/TEAMS:2 (unknown key" report >findings &&
		test_line_count = 1 findings &&
		test_grep ! "needs a valid Leader" report
	)
'

test_done
