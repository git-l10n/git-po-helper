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
		cp "$1" "$dir/review-input.po"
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
		grep -F "msgstr \"Dokument\"" po/review-output.po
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
		git $HELPER agent-run review --report artifacts --review-context=artifacts/review-context.json >../offline-current &&
		git $HELPER agent-run report artifacts >../offline-legacy
	) &&
	assert_saved_context offline-current &&
	assert_saved_context offline-legacy &&
	report_statistics offline-current >offline-stats &&
	report_statistics offline-legacy >legacy-stats &&
	test_cmp expected-stats offline-stats &&
	test_cmp expected-stats legacy-stats
'

test_expect_success "digest mismatch hides provenance and preserves review effects" '
	echo "# Changed input bytes" >>offline/artifacts/review-input.po &&
	rm offline/artifacts/review-output.po &&
	(
		GIT_CEILING_DIRECTORIES="$PWD" &&
		export GIT_CEILING_DIRECTORIES &&
		cd offline &&
		git $HELPER agent-run review --report artifacts --review-context=artifacts/review-context.json >../mismatch 2>../warning
	) &&
	grep -F "Review context: unavailable" mismatch &&
	! grep -E "Review (file|range):|Base commit:|Head commit:" mismatch &&
	grep -F "review-context.json" warning &&
	report_statistics mismatch >mismatch-stats &&
	test_cmp expected-stats mismatch-stats &&
	grep -F "msgstr \"Dokument\"" offline/artifacts/review-output.po
'

test_done
