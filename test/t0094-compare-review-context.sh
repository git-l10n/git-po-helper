#!/bin/sh

test_description="compare embedded review context for the manual review flow"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"

test_expect_success "manual compare saves provenance for the report" '
	mkdir po &&
	cat >po/de.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Content-Type: text/plain; charset=UTF-8\n"

	msgid "File"
	msgstr "Alt"
	EOF
	git add po &&
	git commit -m "Base translation" &&
	sed s/Alt/Datei/ po/de.po >updated.po &&
	mv updated.po po/de.po &&
	git commit -am "Update translation" &&
	git $HELPER compare --commit HEAD -o ./po/review-input.json &&
	grep -F "\"schema_version\": 1" po/review-input.json &&
	grep -F "\"context\": {" po/review-input.json &&
	rm po/review-input.json &&
	git $HELPER compare --json --commit HEAD -o "$PWD/po/review-input.json" &&
	echo "{\"issues\":[{\"msgid\":\"File\",\"score\":1,\"suggest_msgstr\":\"Dokument\"}]}" >po/review-result-1.json &&
	git $HELPER agent-run review --report po >report &&
	grep -F "Review range: HEAD^..HEAD" report &&
	grep -F "Commits: 1" report &&
	grep -F "Dokument" po/review-output.json
'

test_expect_success "compare can omit context and generic gettext commands keep their format" '
	git $HELPER compare --json --without-context --commit HEAD -o ordinary.json &&
	git $HELPER msg-select --json po/review-input.json >selected.json &&
	grep -F "\"entries\": [" selected.json &&
	git $HELPER msg-cat --json po/review-input.json >merged.json &&
	grep -F "\"entries\": [" merged.json &&
	! grep -E "\"schema_version\"|\"context\"" ordinary.json selected.json merged.json
'

test_expect_success "compare includes context in JSON on stdout and at custom paths" '
	echo "msgid \"Unrelated source\"" >po/git.pot &&
	echo "msgstr \"\"" >>po/git.pot &&
	git $HELPER compare --json --commit HEAD >stdout.json &&
	grep -F "\"context\": {" stdout.json &&
	git $HELPER compare --with-context --commit HEAD -o - >explicit.json &&
	test_cmp stdout.json explicit.json &&
	git $HELPER compare --with-context --commit HEAD -o custom.json &&
	test_cmp stdout.json custom.json &&
	! grep -F "\"checks\":" stdout.json explicit.json custom.json po/review-input.json &&
	rm po/git.pot &&
	git $HELPER compare --with-context --since HEAD po/de.po >empty-context.json &&
	grep -F "\"entries\": []" empty-context.json &&
	grep -F "\"input_digest\":" empty-context.json
'

test_expect_success "compare can suppress context at the standard review input path" '
	mkdir -p plain/po &&
	(
		cd plain &&
		git $HELPER compare --without-context --commit HEAD ../po/de.po -o po/review-input.json &&
		test_cmp ../ordinary.json po/review-input.json
	)
'

test_expect_success "compare rejects incompatible context options and PO output paths" '
	test_must_fail git $HELPER compare --with-context --without-context --commit HEAD 2>err &&
	grep -F "mutually exclusive" err &&
	test_must_fail git $HELPER compare --with-context --commit HEAD -o rejected.PO 2>err &&
	grep -F "cannot be written to a .po file" err &&
	test_path_is_missing rejected.PO &&
	test_must_fail git $HELPER compare --json --commit HEAD -o rejected.po 2>err &&
	grep -F "cannot be written to a .po file" err &&
	test_path_is_missing rejected.po &&
	test_must_fail git $HELPER compare --with-context --no-header --commit HEAD 2>err &&
	grep -F "cannot be used with" err
'

test_expect_success "compare refuses to overwrite an ordinary review input" '
	cp po/review-input.json embedded.json &&
	cp ordinary.json po/review-input.json &&
	test_must_fail git $HELPER compare --json --commit HEAD -o po/review-input.json 2>err &&
	test_cmp ordinary.json po/review-input.json &&
	grep -F "without a review context" err &&
	mv embedded.json po/review-input.json
'

test_expect_success "ordinary compare modes still work with the default review output path" '
	rm po/review-input.json &&
	git $HELPER compare --stat --commit HEAD -o po/review-input.json >stat &&
	grep -F "1 changed" stat &&
	git $HELPER compare --msgid --assert-no-changes --commit HEAD -o po/review-input.json &&
	test_must_be_empty po/review-input.json &&
	git $HELPER compare --no-header --assert-changes --commit HEAD -o po/review-input.json &&
	grep -F "Datei" po/review-input.json
'

test_expect_success "explicit compare paths in a subdirectory resolve from that directory" '
	mkdir -p subdir/po &&
	sed s/Datei/Unterordner/ po/de.po >subdir/po/de.po &&
	git add subdir/po/de.po &&
	git commit -m "Add a nested translation" &&
	sed s/Unterordner/Lokal/ subdir/po/de.po >updated.po &&
	mv updated.po subdir/po/de.po &&
	git commit -am "Change the nested translation" &&
	(
		cd subdir &&
		git $HELPER compare --commit HEAD po/de.po -o po/review-input.json &&
		grep -F "\"Lokal\"" po/review-input.json &&
		grep -F "\"new_file\": \"subdir/po/de.po\"" po/review-input.json &&
		git $HELPER compare --commit HEAD ./po/de.po -o ./po/review-input.json &&
		git $HELPER compare --commit HEAD "$PWD/po/de.po" -o "$PWD/po/review-input.json" &&
		git $HELPER compare --stat --commit HEAD po/de.po >stat &&
		grep -F "1 changed" stat &&
		git $HELPER compare --json --commit HEAD po/de.po -o ordinary.json &&
		grep -F "\"Lokal\"" ordinary.json &&
		rm po/review-input.json
	)
'

test_expect_success "compare sources and review output can be in different directories" '
	(
		cd subdir &&
		git $HELPER compare ../po/de.po po/de.po -o po/review-input.json &&
		grep -F "\"Lokal\"" po/review-input.json &&
		git $HELPER compare "$PWD/../po/de.po" ./po/de.po -o "$PWD/po/review-input.json" &&
		rm po/review-input.json
	)
'

test_expect_success "compare auto-selects a repository-relative PO from a subdirectory" '
	sed s/Datei/Wurzel/ po/de.po >updated.po &&
	mv updated.po po/de.po &&
	git commit -am "Change only the root translation" &&
	(
		cd subdir &&
		git $HELPER compare --commit HEAD -o po/review-input.json &&
		grep -F "\"Wurzel\"" po/review-input.json &&
		grep -F "\"new_file\": \"po/de.po\"" po/review-input.json
	)
'

test_expect_success "compare retains Git object paths in a bare repository" '
	git clone --bare . bare.git &&
	(
		cd bare.git &&
		git $HELPER compare --stat --commit HEAD po/de.po >stat &&
		grep -F "1 changed" stat &&
		git $HELPER compare --json --commit HEAD po/de.po -o ordinary.json &&
		grep -F "\"Wurzel\"" ordinary.json
	)
'

test_expect_success "worktree-to-commit JSON records the comparison direction and resumes safely" '
	worktree_head=$(git rev-parse HEAD) &&
	sed s/Wurzel/Ziel/ po/de.po >updated.po &&
	mv updated.po po/de.po &&
	git commit -am "Change the target translation" &&
	git tag compare-target &&
	target_head=$(git rev-parse HEAD) &&
	git checkout --detach "$worktree_head" &&
	sed s/Wurzel/Arbeitsbaum/ po/de.po >updated.po &&
	mv updated.po po/de.po &&
	rm po/review-input.json po/review-result.json po/review-result-1.json po/review-output.json &&
	git $HELPER compare --with-context -r ..compare-target po/de.po -o po/review-input.json &&
	grep -F "\"schema_version\": 1" po/review-input.json &&
	grep -F "\"worktree_head_commit\": \"$worktree_head\"" po/review-input.json &&
	grep -F "\"head_commit\": \"$target_head\"" po/review-input.json &&
	grep -F "\"old_source_digest\": \"sha256:" po/review-input.json &&
	grep -F "\"uncommitted_changes\": true" po/review-input.json &&
	grep -F "\"subject\": \"Change the target translation\"" po/review-input.json &&
	grep -F "\"Ziel\"" po/review-input.json &&
	! grep -E "\"(base_commit|old_revision|new_source_digest)\"" po/review-input.json &&
	git $HELPER compare --with-context -r ..compare-target >auto.json &&
	test_cmp po/review-input.json auto.json &&
	git $HELPER compare --with-context -r "..$target_head" po/de.po -o po/review-input.json &&
	echo "{\"issues\":[]}" >po/review-result.json &&
	git $HELPER agent-run review --report po >reverse-report &&
	grep -F "WORKTREE..compare-target" reverse-report &&
	grep -F "Worktree HEAD:" reverse-report &&
	cp po/review-input.json saved-reverse.json &&
	sed s/Arbeitsbaum/Geaendert/ po/de.po >updated.po &&
	mv updated.po po/de.po &&
	test_must_fail git $HELPER compare --with-context -r ..compare-target po/de.po -o po/review-input.json 2>err &&
	grep -F "does not match the saved context" err &&
	test_cmp saved-reverse.json po/review-input.json
'

test_expect_success "a missing worktree catalog is empty in either direction" '
	rm po/de.po &&
	git $HELPER compare --with-context -r ..compare-target po/de.po >from-missing.json &&
	grep -F "\"old_source_digest\": \"missing\"" from-missing.json &&
	grep -F "\"Ziel\"" from-missing.json &&
	git $HELPER compare --with-context --since compare-target po/de.po >to-missing.json &&
	grep -F "\"new_source_digest\": \"missing\"" to-missing.json &&
	grep -F "\"entries\": []" to-missing.json &&
	git $HELPER compare --stat --since compare-target po/de.po >removed &&
	grep -F "1 removed" removed &&
	git $HELPER compare --stat -r ..compare-target po/de.po >added &&
	grep -F "1 new" added &&
	git $HELPER compare --json --without-context -r ..compare-target po/de.po >ordinary-reverse.json &&
	grep -F "\"Ziel\"" ordinary-reverse.json &&
	! grep -F "\"context\"" ordinary-reverse.json &&
	>po/de.po &&
	git $HELPER compare --with-context -r ..compare-target po/de.po >from-empty.json &&
	grep -F "\"old_source_digest\": \"sha256:" from-empty.json &&
	test_must_fail git $HELPER compare --with-context po/de.po po/missing.po 2>err &&
	grep -F "fail to access file" err
'

test_expect_success "commit comparisons keep valid context when a catalog is added or deleted" '
	git checkout --detach -f compare-target &&
	git rm po/de.po &&
	git commit -m "Delete the translation catalog" &&
	git $HELPER compare --with-context --commit HEAD po/de.po >deleted.json &&
	grep -F "\"entries\": []" deleted.json &&
	grep -F "\"subject\": \"Delete the translation catalog\"" deleted.json &&
	git $HELPER compare --with-context -r HEAD..compare-target po/de.po >restored.json &&
	grep -F "\"Ziel\"" restored.json &&
	! grep -F "\"worktree_head_commit\"" restored.json
'

test_done
