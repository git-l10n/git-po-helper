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

test_expect_success "generic compare and msg-select retain gettext JSON format" '
	git $HELPER compare --json --commit HEAD -o ordinary.json &&
	git $HELPER msg-select --json po/review-input.json >selected.json &&
	grep -F "\"entries\": [" selected.json &&
	git $HELPER msg-cat --json po/review-input.json >merged.json &&
	grep -F "\"entries\": [" merged.json &&
	! grep -E "\"schema_version\"|\"context\"" ordinary.json selected.json merged.json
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

test_done
