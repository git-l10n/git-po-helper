#!/bin/sh

test_description="compare --review-context for the manual review flow"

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
	git $HELPER compare --json --commit HEAD -o ./po/review-input.json &&
	test_path_is_file po/review-context.json &&
	rm po/review-input.json po/review-context.json &&
	git $HELPER compare --json --commit HEAD -o "$PWD/po/review-input.json" &&
	test_path_is_file po/review-context.json &&
	echo "{\"issues\":[{\"msgid\":\"File\",\"score\":1,\"suggest_msgstr\":\"Dokument\"}]}" >po/review-result-1.json &&
	git $HELPER agent-run review --report po >report &&
	grep -F "Review range: HEAD^..HEAD" report &&
	grep -F "Commits: 1" report &&
	grep -F "Dokument" po/review-output.json
'

test_expect_success "compare refuses to adopt an input without matching context" '
	test_must_fail git $HELPER compare --json --commit HEAD po/de.po \
		--review-context=metadata -o po/review-input.json 2>err &&
	test_path_is_missing metadata &&
	grep -F "without a review context" err
'

report_custom_input () {
	dir=$1 &&
	input=$2 &&
	shift 2 &&
	context="$dir/review-result-context.json" &&
	mkdir "$dir" &&
	git $HELPER compare "$@" --commit HEAD po/de.po \
		--review-context="$context" -o "$dir/$input" &&
	sed '2i\
  "total_entries": 99,
' "$context" >metadata &&
	mv metadata "$context" &&
	cp po/review-result-1.json "$dir/review-result-1.json" &&
	git $HELPER agent-run review --report "$dir" --review-context="$PWD/$context" >report &&
	grep -F "Review range: HEAD^..HEAD" report &&
	grep -F "Total entries: 1" report &&
	grep -E '"total_entries": *1[,}]' "$dir/review-result.json"
}

test_expect_success "report uses the recorded name and format of a custom input" '
	report_custom_input custom changes --json &&
	grep -F "Dokument" custom/review-output.json
'

test_expect_success "batch aggregation excludes custom input and context files" '
	report_custom_input batch-names review-result-input.json &&
	grep -F "Dokument" batch-names/review-output.po
'

test_expect_success "ordinary compare modes still work with the default review output path" '
	rm po/review-input.json po/review-context.json &&
	git $HELPER compare --stat --commit HEAD -o po/review-input.json >stat &&
	grep -F "1 changed" stat &&
	git $HELPER compare --msgid --assert-no-changes --commit HEAD -o po/review-input.json &&
	test_must_be_empty po/review-input.json &&
	git $HELPER compare --no-header --assert-changes --commit HEAD -o po/review-input.json &&
	grep -F "Datei" po/review-input.json &&
	test_path_is_missing po/review-context.json
'

test_done
