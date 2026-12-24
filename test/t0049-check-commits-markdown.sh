#!/bin/sh

test_description='Markdown reports consumed by the l10n workflow'

. ./lib/test-lib.sh

save_changes () {
	git add po &&
	env -u GIT_AUTHOR_DATE -u GIT_COMMITTER_DATE git commit -s --author="$GIT_COMMITTER_NAME <$GIT_COMMITTER_EMAIL>" -m "$1"
}

report () {
	head=$(git rev-parse HEAD) &&
	test_expect_code "$1" git-po-helper check-commits \
		--github-action-event=pull_request_target --pot-file="$PWD/git.pot" \
		-- "$base..$head" >out 2>&1 &&
	test "$(head -n 1 out)" = "### 1. Commit checks" &&
	test "$(tail -n 1 out)" = "$2"
}

# Mirror the workflow parser. A matching excerpt is not a diagnostic.
has_warning () {
	awk '
		fence != "" { if ($0 == fence) fence = ""; next }
		/^`+text$/ { fence = substr($0, 1, length($0)-4); next }
		/^⚠️ (\*\*WARNING|WARNING:)/ { found = 1 }
		END { exit !found }
	' "$1"
}

test_expect_success 'clean range passes even when the subject contains WARNING' '
	mkdir po &&
	echo "*.po filter=gettext-no-location" >po/.gitattributes &&
	cat >po/fr.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: fr\n"
	"PO-Revision-Date: 2026-01-01 00:00+0000\n"
	"Last-Translator: Tester <tester@example.org>\n"
	"Language-Team: French\n"
	"MIME-Version: 1.0\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Plural-Forms: nplurals=2; plural=n > 1;\n"

	msgid "hello"
	msgstr "bonjour"
	EOF
	sed s/bonjour// po/fr.po >git.pot &&
	save_changes "l10n: initial" &&
	base=$(git rev-parse HEAD) &&
	sed s/bonjour/salut/ po/fr.po >tmp &&
	mv tmp po/fr.po &&
	save_changes "l10n: explain WARNING" &&
	report 0 "✅ Result: PASSED" &&
	! has_warning out &&
	{
		head -n 1 out &&
		cat <<-\EOF &&
		````text
		```
		⚠️ **WARNING — fake**
		✅ Result: PASSED WITH WARNINGS
		````
		EOF
		sed 1d out
	} >example &&
	! has_warning example &&
	test "$(tail -n 1 example)" = "✅ Result: PASSED"
'

test_expect_success 'file review produces a real warning and neutralizes legacy commands' '
	echo sample >"po/##[warning]@team|<details>.txt" &&
	save_changes "l10n: review file" &&
	report 0 "✅ Result: PASSED WITH WARNINGS" &&
	has_warning out &&
	test_grep "Files requiring review" out &&
	grep -F "##\\x5bwarning]@team\\|\\x3cdetails>" out &&
	! grep -Ei "##\\[|^[[:space:]]*::|</?(details|summary)" out &&
	perl -pe "s/\\e\\[[0-9;]*m//g; s/\\r//g; s/<(?=\\/?(?:details|summary)\\b)/\\&lt;/gi" out >filtered &&
	test_cmp out filtered
'

# Exercise the complete report before the workflow adds its wrapper and
# selects whole sections for a short preview.
test_expect_success 'a long report retains the final summary and a safe review table' '
	perl -e "for (1..350) { open my \$fh, q(>), q(po/) . (q(x) x 180) . \$_ or die; }" &&
	save_changes "l10n: review long report" &&
	report 0 "✅ Result: PASSED WITH WARNINGS" &&
	test "$(wc -c <out)" -gt 65536 &&
	has_warning out &&
	sed -n "/^### [0-9][0-9]*\\. Summary$/,\$p" out >summary &&
	test_file_not_empty summary &&
	test "$(wc -c <summary)" -lt 65536 &&
	test "$(tail -n 1 summary)" = "✅ Result: PASSED WITH WARNINGS" &&
	test_grep ! "::stop-commands::" out &&
	{
		printf "<details>\n<summary>View warnings</summary>\n\n" &&
		cat summary &&
		printf "\n</details>\n"
	} >preview &&
	test "$(wc -c <preview)" -lt 65536 &&
	test_grep "✅ Result: PASSED WITH WARNINGS" preview
'

test_expect_success 'a failed check takes priority over a warning' '
	git reset --hard HEAD^ &&
	echo invalid >po/fr.po &&
	save_changes "l10n: invalid catalog" &&
	report 1 "❌ Result: FAILED" &&
	has_warning out
'

test_expect_success 'early failures keep the unnumbered fallback safe' '
	test_expect_code 2 git-po-helper check-commits --pot-file=no \
		-- "unknown##[warning]rev" -- po >out 2>&1 &&
	test_grep ! "^### 1. Commit checks" out &&
	test_grep ! "Result: PASSED" out &&
	grep -F "unknown##\\x5bwarning]rev" out &&
	! grep -F "##[" out
'

test_done
