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
	git $HELPER compare --json --commit HEAD po/de.po \
		--review-context=po/review-context.json -o po/review-input.json &&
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

test_done
