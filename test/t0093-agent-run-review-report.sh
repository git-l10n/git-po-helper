#!/bin/sh

test_description="test review report provenance across HEAD changes and copies"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"

test_expect_success "generate review artifacts with a mock agent" '
	git init review-repo &&
	(
		cd review-repo &&
		mkdir po &&
		echo "Review translations." >po/AGENTS.md &&
		cat >po/de.po <<-\EOF &&
		msgid ""
		msgstr ""
		"Content-Type: text/plain; charset=UTF-8\n"

		msgid "File"
		msgstr "Alt"
		EOF
		git add po &&
		git commit -m "Base translation" &&
		git tag original-base &&
		sed s/Alt/Datei/ po/de.po >updated.po &&
		mv updated.po po/de.po &&
		git commit -am "Update reviewed translation" &&
		git tag reviewed-head &&
		cat >mock-review <<-\EOF &&
		#!/bin/sh
		set -e
		dir=${1%/*}
		cat >"$dir/review-result.json" <<-JSON
		{"total_entries":1,"issues":[{"msgid":"File","score":1,"description":"Prefer Dokument","suggest_msgstr":"Dokument"}]}
		JSON
		EOF
		chmod +x mock-review &&
		cat >.git-po-helper.yaml <<-\EOF &&
		agents:
		  mock:
		    cmd: ["./mock-review", "{{.source}}"]
		    kind: echo
		EOF
		git $HELPER agent-run review --agent mock \
			--range original-base..reviewed-head po/de.po >../immediate &&
		grep -F "Review file: po/de.po" ../immediate &&
		grep -F "\"Dokument\"" po/review-output.json
	)
'

assert_saved_context () {
	report=$1 &&
	grep -F "Review file: po/de.po" "$report" &&
	grep -F "Review range: original-base..reviewed-head" "$report" &&
	grep -F "Base commit: $base (original-base)" "$report" &&
	grep -F "Head commit: $head (reviewed-head)" "$report" &&
	grep -F "Commits: 1" "$report" &&
	grep -F "$head Update reviewed translation" "$report"
}

report_statistics () {
	grep -E "Review score:|Total entries:|Prefer Dokument" "$1"
}

test_expect_success "review --report uses saved endpoints after HEAD moves" '
	base=$(git -C review-repo rev-parse --short=12 original-base) &&
	head=$(git -C review-repo rev-parse --short=12 reviewed-head) &&
	git -C review-repo commit --allow-empty -m "Move HEAD" &&
	git -C review-repo $HELPER agent-run review --report po >current &&
	assert_saved_context current &&
	grep -F "Review score: 33/100" current &&
	grep -F "Total entries: 1" current &&
	grep -F "Prefer Dokument" current &&
	report_statistics immediate >expected-stats &&
	report_statistics current >current-stats &&
	test_cmp expected-stats current-stats
'

test_expect_success "both report commands use copied artifacts outside Git" '
	mkdir offline &&
	cp -R review-repo/po offline/artifacts &&
	(
		GIT_CEILING_DIRECTORIES="$PWD" &&
		export GIT_CEILING_DIRECTORIES &&
		cd offline &&
		test_must_fail git rev-parse --git-dir &&
		git $HELPER agent-run review --report artifacts >../offline-current &&
		git $HELPER agent-run report artifacts >../offline-legacy
	) &&
	assert_saved_context offline-current &&
	assert_saved_context offline-legacy &&
	grep -F "authoritative list" offline-current &&
	grep -F "authoritative list" offline-legacy &&
	report_statistics offline-current >offline-stats &&
	report_statistics offline-legacy >legacy-stats &&
	test_cmp expected-stats offline-stats &&
	test_cmp expected-stats legacy-stats
'

test_expect_success "digest mismatch hides provenance and preserves review effects" '
	sed s/Datei/Geaendert/ offline/artifacts/review-input.json >changed-input &&
	mv changed-input offline/artifacts/review-input.json &&
	rm offline/artifacts/review-output.json &&
	(
		GIT_CEILING_DIRECTORIES="$PWD" &&
		export GIT_CEILING_DIRECTORIES &&
		cd offline &&
		git $HELPER agent-run review --report artifacts >../mismatch 2>../warning
	) &&
	grep -F "Review context: unavailable" mismatch &&
	! grep -E "Review (file|range):|Base commit:|Head commit:" mismatch &&
	grep -F "review input digest does not match" warning &&
	grep -F "Review precheck unavailable: input digest does not match" warning &&
	report_statistics mismatch >mismatch-stats &&
	test_cmp expected-stats mismatch-stats &&
	grep -F "\"Dokument\"" offline/artifacts/review-output.json
'

test_expect_success "report completes a missing POT check using the artifact worktree" '
	cp -R review-repo backfill-repo &&
	git init caller-repo &&
	mkdir caller-repo/po &&
	printf "msgid \"File\"\nmsgstr \"\"\n" >caller-repo/po/git.pot &&
	cp backfill-repo/po/review-result.json pending-result.json &&
	grep -F "\"pot_status\": \"missing\"" pending-result.json &&
	env GIT_DIR="$PWD/caller-repo/.git" GIT_WORK_TREE="$PWD/caller-repo" git $HELPER agent-run review --report "$PWD/backfill-repo/po" >pending &&
	grep -F "authoritative list" pending &&
	test_cmp pending-result.json backfill-repo/po/review-result.json &&
	echo "not a POT" >backfill-repo/po/git.pot &&
	git -C caller-repo $HELPER agent-run review --report "$PWD/backfill-repo/po" >invalid-pot &&
	grep -F "authoritative list" invalid-pot &&
	test_cmp pending-result.json backfill-repo/po/review-result.json &&
	printf "msgid \"File\"\nmsgstr \"\"\n\nmsgid \"File\"\nmsgstr \"\"\n" >backfill-repo/po/git.pot &&
	git -C caller-repo $HELPER agent-run review --report "$PWD/backfill-repo/po" >duplicate-pot &&
	grep -F "authoritative list" duplicate-pot &&
	test_cmp pending-result.json backfill-repo/po/review-result.json &&
	printf "msgid \"Unrelated\"\nmsgstr \"\"\n" >backfill-repo/po/git.pot &&
	rm backfill-repo/po/de.po &&
	env GIT_DIR="$PWD/caller-repo/.git" GIT_WORK_TREE="$PWD/caller-repo" git $HELPER agent-run review --report "$PWD/backfill-repo/po" >backfilled &&
	grep -F "Critical (non-authoritative entries): 1" backfilled &&
	! grep -F "skipped checking" backfilled &&
	grep -F "\"pot_status\": \"checked\"" backfill-repo/po/review-result.json &&
	cp backfill-repo/po/review-result.json checked-result.json &&
	cp caller-repo/po/git.pot backfill-repo/po/git.pot &&
	git -C caller-repo $HELPER agent-run review --report "$PWD/backfill-repo/po" >checked-again &&
	test_cmp backfilled checked-again &&
	test_cmp checked-result.json backfill-repo/po/review-result.json
'

test_expect_success "report backfills legacy missing-POT warnings but not mismatched inputs" '
	cp -R review-repo legacy-backfill &&
	sed "s/\"pot_status\"/\"legacy_pot_status\"/" legacy-backfill/po/review-result.json >legacy-result.json &&
	mv legacy-result.json legacy-backfill/po/review-result.json &&
	printf "msgid \"Unrelated\"\nmsgstr \"\"\n" >legacy-backfill/po/git.pot &&
	cp -R legacy-backfill mismatch-backfill &&
	echo >>mismatch-backfill/po/review-input.json &&
	git -C mismatch-backfill $HELPER agent-run review --report po >mismatch-precheck 2>mismatch-warning &&
	grep -F "Review precheck unavailable: input digest does not match" mismatch-warning &&
	! grep -F "\"pot_status\": \"checked\"" mismatch-backfill/po/review-result.json &&
	git -C legacy-backfill $HELPER agent-run review --report po >legacy-backfilled &&
	grep -F "Critical (non-authoritative entries): 1" legacy-backfilled &&
	grep -F "\"pot_status\": \"checked\"" legacy-backfill/po/review-result.json
'

test_expect_success "manual report and local resume initialize the same precheck" '
	cp -R review-repo manual-report &&
	(
		cd manual-report &&
		rm po/review-input.json po/review-result.json po/review-output.json &&
		printf "msgid \"Unrelated\"\nmsgstr \"\"\n" >po/git.pot &&
		cat >>po/de.po <<-EOF &&

		#~ msgid "New obsolete source"
		#~ msgstr "Obsolete translation"
		EOF
		git $HELPER compare --json --since original-base po/de.po -o po/review-input.json &&
		echo "{\"issues\":[]}" >po/review-result-1.json &&
		cat >mock-review <<-EOF
		#!/bin/sh
		touch agent-called
		exit 1
		EOF
	) &&
	cp -R manual-report local-resume &&
	cp -R manual-report changed-sources &&
	echo "# Changed after review" >>changed-sources/po/de.po &&
	git -C changed-sources $HELPER agent-run review --report po >changed-source-report 2>changed-source-warning &&
	grep -F "no longer matches the review" changed-source-warning &&
	grep -F "no saved check results" changed-source-report &&
	! grep -F "\"precheck\":" changed-sources/po/review-result.json &&
	git -C manual-report $HELPER agent-run review --report po >manual-summary &&
	grep -F "Critical (non-authoritative entries): 1" manual-summary &&
	grep -F "Critical (obsolete entries): 1" manual-summary &&
	grep -F "\"precheck\":" manual-report/po/review-result.json &&
	echo "{\"issues\":[]}" >local-resume/po/review-result.json &&
	git -C local-resume $HELPER agent-run review --agent mock --use-local-orchestration --since original-base po/de.po >local-summary &&
	grep -F "Critical (non-authoritative entries): 1" local-summary &&
	grep -F "Critical (obsolete entries): 1" local-summary &&
	test_path_is_missing local-resume/agent-called &&
	test_path_is_missing manual-report/agent-called
'

test_expect_success "historical review uses the working tree POT and saves its risks" '
	grep -F "authoritative list" immediate &&
	cat >review-repo/po/git.pot <<-EOF &&
	msgid "Something else"
	msgstr ""
	EOF
	rm review-repo/po/review-input.json review-repo/po/review-result.json review-repo/po/review-output.json &&
	git -C review-repo $HELPER agent-run review --agent mock \
		--range original-base..reviewed-head po/de.po >with-pot &&
	grep -F "Issues (Non-authoritative entries)" with-pot &&
	grep -F "msgstr: \"Datei\"" with-pot &&
	grep -F "\"precheck\":" review-repo/po/review-result.json &&
	! grep -F "\"checks\":" review-repo/po/review-input.json &&
	rm review-repo/po/git.pot &&
	git -C review-repo $HELPER agent-run review --report po >saved-pot &&
	grep -Fx "  - Critical (non-authoritative entries): 1" saved-pot &&
	! grep -F "Critical (obsolete entries):" saved-pot &&
	grep -Fx "  - Critical (P0): 0" saved-pot &&
	grep -Fx "  - Major (P1): 1" saved-pot &&
	sed -n "/^⚠️ /p" saved-pot >actual-sections &&
	cat >expected-sections <<-EOF &&
	⚠️ Issues (P0/P1/P2)
	⚠️ Issues (Non-authoritative entries)
	EOF
	test_cmp expected-sections actual-sections &&
	! grep -F "For full review details" saved-pot &&
	! grep -F "P0: entry absent from authoritative po/git.pot" saved-pot &&
	grep -Fx "  1. Missing from \`po/git.pot\`. May be unrelated." saved-pot &&
	grep -Fx "     - \`msgid: \"File\"\`" saved-pot &&
	grep -Fx "     - \`msgstr: \"Datei\"\`" saved-pot
'

test_expect_success "legacy review artifacts are reopened without backfilling checks" '
	cp -R review-repo legacy-repo &&
	(
		cd legacy-repo &&
		git $HELPER compare --json --without-context --range original-base..reviewed-head po/de.po -o catalog.json &&
		mv catalog.json po/review-input.json &&
		git $HELPER agent-run review --report po >current &&
		git $HELPER agent-run report po >legacy &&
		test_cmp current legacy &&
		grep -F "no saved check results" current &&
		grep -F "Review score: 33/100" current &&
		grep -F "\"Dokument\"" po/review-output.json
	)
'

test_expect_success "local orchestration reports checks alongside the agent score" '
	cp -R review-repo local-repo &&
	(
		cd local-repo &&
		rm po/review-input.json po/review-result.json po/review-output.json &&
		cat >mock-local <<-EOF &&
		#!/bin/sh
		touch local-agent-called
		echo "{\"issues\":[]}" >"\$1"
		EOF
		chmod +x mock-local &&
		cat >>.git-po-helper.yaml <<-EOF &&
		  local:
		    cmd: ["./mock-local", "{{.dest}}"]
		    kind: echo
		EOF
		git $HELPER agent-run review --agent local --use-local-orchestration \
			--range original-base..reviewed-head po/de.po >live &&
		test_path_is_file local-agent-called &&
		grep -F "\"precheck\":" po/review-result.json &&
		! grep -F "\"precheck\":" po/review-result-1.json &&
		grep -F "Review score: 100/100" live &&
		grep -F "authoritative list" live
	)
'

test_expect_success "reviewing only obsolete additions saves a report without running an agent" '
	cp -R review-repo obsolete-prompt &&
	cp -R review-repo obsolete-local &&
	for mode in prompt local
	do
		(
			cd "obsolete-$mode" &&
			rm po/review-input.json po/review-result.json po/review-output.json &&
			cat >>po/de.po <<-EOF &&

			#~ msgid "Obsolete source"
			#~ msgstr "Obsolete translation"
			EOF
			cat >mock-review <<-EOF &&
			#!/bin/sh
			touch agent-called
			exit 1
			EOF
			case "$mode" in
			local) local_review=true ;;
			*) local_review=false ;;
			esac &&
			test_must_fail git $HELPER agent-run review --agent mock \
				--use-local-orchestration="$local_review" po/de.po >live 2>live-errors &&
			grep -F "no entries reviewed" live &&
			grep -F "P0: new obsolete entry" live &&
			grep -F "\"entries\": []" po/review-input.json &&
			test_path_is_missing agent-called &&
			grep -F "\"precheck\":" po/review-result.json &&
			grep -F "\"total_entries\": 0" po/review-result.json &&
			grep -F "\"issues\": []" po/review-result.json &&
			test_path_is_missing po/review-output.json &&
			git $HELPER agent-run review --report po >current &&
			git $HELPER agent-run report po >legacy &&
			test_cmp current legacy &&
			! grep -F "Critical (non-authoritative entries):" current &&
			grep -Fx "  - Critical (obsolete entries): 1" current &&
			grep -Fx "⚠️ Issues (Obsolete entries)" current &&
			! grep -F "P0: new obsolete entry" current &&
			grep -Fx "  1. New obsolete entry. May be unrelated." current &&
			grep -Fx "     - \`msgid: \"Obsolete source\"\`" current &&
			grep -Fx "     - \`msgstr: \"Obsolete translation\"\`" current &&
			! grep -F "Review score" current &&
			printf "msgid \"Unrelated\"\nmsgstr \"\"\n" >po/git.pot &&
			git $HELPER agent-run review --report po >backfilled &&
			grep -F "Critical (obsolete entries): 1" backfilled &&
			! grep -F "Critical (non-authoritative entries):" backfilled &&
			! grep -F "skipped checking" backfilled &&
			grep -F "\"pot_status\": \"checked\"" po/review-result.json &&
			sed "s/\"entries\": \[\]/\"entries\": [{\"msgid\":\"Tampered\"}]/" po/review-input.json >tampered.json &&
			mv tampered.json po/review-input.json &&
			test_must_fail git $HELPER agent-run review --report po >bad 2>bad-errors &&
			grep -F "review input digest does not match" bad-errors &&
			test_must_be_empty bad &&
			test_must_fail git $HELPER agent-run report po >bad-legacy 2>bad-legacy-errors &&
			grep -F "review input digest does not match" bad-legacy-errors &&
			test_must_be_empty bad-legacy &&
			test_must_fail git $HELPER agent-run review --agent mock po/de.po >bad-resume 2>bad-resume-errors &&
			grep -F "review input digest does not match" bad-resume-errors &&
			test_path_is_missing po/review-output.json &&
			test_path_is_missing agent-called
		) || return 1
	done
'

test_done
