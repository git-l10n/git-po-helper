#!/bin/sh

test_description='Markdown reports consumed by the l10n workflow'

. ./lib/test-lib.sh

save_changes () {
	git add po &&
	env -u GIT_AUTHOR_DATE -u GIT_COMMITTER_DATE git commit -s --author="$GIT_COMMITTER_NAME <$GIT_COMMITTER_EMAIL>" -m "$1"
}

# Keep these literal expectations in sync with git-po's l10n.yml comment job.
workflow_report () {
	expected_code=$1 expected_line=$2 &&
	shift 2 &&
	test_expect_code "$expected_code" git-po-helper check-commits --markdown-preview=other.md \
		--github-action-event=pull_request_target "$@" >plain 2>&1 &&
	test "$(tail -n 1 plain)" = "$expected_line" &&
	test "$(tail -n 1 other.md)" = "$expected_line"
}

report () {
	head=$(git rev-parse HEAD) &&
	workflow_report "$1" "$2" --pot-file="$PWD/git.pot" -- "$base..$head" &&
	test_expect_code "$1" git-po-helper check-commits --format=markdown --markdown-preview=preview.md \
		--github-action-event=pull_request_target --pot-file="$PWD/git.pot" \
		-- "$base..$head" >out 2>err &&
	test_must_be_empty err &&
	test "$(head -n 1 out)" = "### 1. Commit checks" &&
	test "$(tail -n 1 out)" = "$2" &&
	test_cmp preview.md other.md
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
	test_cmp out preview.md &&
	git-po-helper check-commits --github-action-event=pull_request_target \
		--pot-file="$PWD/git.pot" -- "$base..$head" >plain 2>&1 &&
	test "$(head -n 1 plain)" = "1. Commit checks" &&
	test_grep "^Check  *Result" plain &&
	test_grep ! "^###\|^|" plain &&
	for format in "" --format=text --format=markdown
	do
		git-po-helper check-commits $format --github-action-event=pull_request_target \
			--pot-file="$PWD/git.pot" --markdown-preview=other.md -- "$base..$head" >actual 2>err &&
		test_must_be_empty err &&
		test_cmp preview.md other.md &&
		git-po-helper check-commits $format --github-action-event=pull_request_target \
			--pot-file="$PWD/git.pot" -- "$base..$head" >without 2>err &&
		test_must_be_empty err &&
		test_cmp without actual || return 1
		case "$format" in
		--format=markdown) test_cmp out actual || return 1 ;;
		*) test_cmp plain actual || return 1 ;;
		esac
	done &&
	test_expect_code 2 git-po-helper check-commits --format=unknown HEAD..HEAD >out 2>err &&
	test_must_be_empty out &&
	test_grep "text or markdown" err
'

test_expect_success 'preview limits include the notice and result but leave the main report alone' '
	for limit in 127 60001 abc
	do
		test_expect_code 2 git-po-helper check-commits --markdown-preview=short.md \
			--markdown-preview-limit="$limit" HEAD..HEAD >err 2>&1 &&
		test_grep "markdown-preview-limit" err || return 1
	done &&
	test_expect_code 2 git-po-helper check-commits --markdown-preview-limit=128 HEAD..HEAD >err 2>&1 &&
	test_grep "requires --markdown-preview" err &&
	for limit in 128 300 60000
	do
		git-po-helper check-commits --markdown-preview=short.md --markdown-preview-limit="$limit" \
			--github-action-event=pull_request_target --pot-file="$PWD/git.pot" -- "$base..$head" >full 2>&1 &&
		test_cmp plain full &&
		test "$(tail -n 1 short.md)" = "✅ Result: PASSED" &&
		test "$(wc -m <short.md)" -le "$limit" || return 1
		if test "$limit" = 60000
		then
			test_cmp preview.md short.md || return 1
		else
			test_grep "Diagnostics truncated" short.md &&
			test_grep "^### .*Summary" short.md || return 1
		fi
	done
'

test_expect_success 'stdout write failures leave an independent incomplete preview' '
	for format in text markdown
	do
		test_expect_code 2 git-po-helper check-commits --format="$format" \
			--github-action-event=pull_request_target --pot-file="$PWD/git.pot" \
			--markdown-preview=broken.md -- "$base..$head" 1</dev/null 2>err &&
		test_grep "cannot write report to stdout" err &&
		test_grep ! "Failed to write to log" err &&
		sed "\$d" preview.md >expected &&
		echo "❌ Result: INCOMPLETE" >>expected &&
		test_cmp expected broken.md &&
		test_expect_code 2 git-po-helper check-commits --format="$format" \
			--pot-file=no --markdown-preview=broken.md HEAD..HEAD 1</dev/null 2>err &&
		test_grep "cannot write report to stdout" err &&
		test "$(tail -n 1 broken.md)" = "❌ Result: INCOMPLETE" || return 1
	done &&
	test_expect_code 2 git-po-helper check-commits --pot-file=no HEAD..HEAD 1</dev/null 2>err &&
	test_grep "cannot write report to stdout" err
'

test_expect_success 'preview rejects descriptor aliases and links before reporting' '
	for stream in stdout stderr
	do
		case "$stream" in
		stdout) fd=1 target=out ;;
		stderr) fd=2 target=err ;;
		esac &&
		> "$target" &&
		ln "$target" "hard-$stream" &&
		ln -s "/dev/$stream" "sym-$stream" || return 1
		for path in "hard-$stream" "/dev/$stream" "/dev/fd/$fd" "sym-$stream"
		do
			test -e "$path" || continue
			test_expect_code 2 git-po-helper check-commits --markdown-preview="$path" \
				--pot-file=no HEAD..HEAD >out 2>err &&
			test_must_be_empty out &&
			test_grep "separate from $stream" err &&
			test_grep ! "Result:" err || return 1
		done
	done
'

test_expect_success 'file review produces a real warning and neutralizes legacy commands' '
	echo sample >"po/##[warning]@team|<details>.txt" &&
	save_changes "l10n: review file" &&
	report 0 "✅ Result: PASSED WITH WARNINGS" &&
	test_cmp out preview.md &&
	test_grep "Files requiring review" out &&
	grep -F "##\\x5bwarning]@team\\|\\x3cdetails>" out &&
	! grep -Ei "##\\[|^[[:space:]]*::|</?(details|summary)" out &&
	perl -pe "s/\\e\\[[0-9;]*m//g; s/\\r//g; s/<(?=\\/?(?:details|summary)\\b)/\\&lt;/gi" out >filtered &&
	test_cmp out filtered &&
	grep -F "##\\x5bwarning]@team|<details>.txt" plain
'

# The preview must omit the entire oversized table, including its heading.
test_expect_success 'a long report retains the final summary and a safe review table' '
	perl -e "for (1..350) { open my \$fh, q(>), q(po/) . (q(x) x 180) . \$_ or die; }" &&
	save_changes "l10n: review long report" &&
	report 0 "✅ Result: PASSED WITH WARNINGS" &&
	test "$(wc -c <out)" -gt 65536 &&
	test_grep "Diagnostics truncated" preview.md &&
	test_grep "^### 2. File checks" out &&
	test_grep ! "^### 2. File checks" preview.md &&
	test "$(wc -m <preview.md)" -le 60000 &&
	sed -n "/^### [0-9][0-9]*\\. Summary$/,\$p" out >summary &&
	test_file_not_empty summary &&
	sed -n "/^### [0-9][0-9]*\\. Summary$/,\$p" preview.md >actual &&
	test_cmp summary actual &&
	test_grep ! "::stop-commands::" out
'

test_expect_success 'a failed check takes priority over a warning' '
	git reset --hard HEAD^ &&
	echo invalid >po/fr.po &&
	save_changes "l10n: invalid catalog" &&
	report 1 "❌ Result: FAILED" &&
	test_cmp out preview.md &&
	test_expect_code 1 git-po-helper check-commits --markdown-preview=short.md --markdown-preview-limit=128 \
		--github-action-event=pull_request_target --pot-file="$PWD/git.pot" -- "$base..$head" >full 2>&1 &&
	test_grep "Diagnostics truncated" short.md &&
	test "$(tail -n 1 short.md)" = "❌ Result: FAILED" &&
	test "$(tail -n 1 full)" = "❌ Result: FAILED"
'

test_expect_success 'early failures keep the unnumbered fallback safe' '
	workflow_report 2 "❌ Result: INCOMPLETE" --pot-file=no -- "unknown##[warning]rev" -- po &&
	echo stale >preview.md &&
	test_expect_code 2 git-po-helper check-commits --markdown-preview=preview.md --pot-file=no \
		-- "unknown##[warning]rev" -- po >out 2>&1 &&
	test "$(tail -n 1 preview.md)" = "❌ Result: INCOMPLETE" &&
	test "$(tail -n 1 out)" = "❌ Result: INCOMPLETE" &&
	test_grep "unknown" preview.md &&
	test_grep ! "stale" preview.md &&
	test_grep ! "^### 1. Commit checks" out &&
	test_grep ! "Result: PASSED" out &&
	grep -F "unknown##\\x5bwarning]rev" out &&
	! grep -F "##[" out
'

test_expect_success 'preview write failures are execution errors' '
	test_expect_code 2 git-po-helper check-commits --markdown-preview=missing/preview.md \
		--pot-file=no HEAD..HEAD >out 2>err &&
	test_grep "cannot write Markdown preview" err &&
	test_grep ! "cannot write Markdown preview" out &&
	test "$(tail -n 1 out)" = "❌ Result: INCOMPLETE" &&
	test "$(grep -c Result: out)" = 1 &&
	test_expect_code 2 git-po-helper check-commits --markdown-preview= HEAD..HEAD >out 2>&1 &&
	test_grep "requires a file name" out &&
	test_expect_code 2 git-po-helper check-commits --markdown-preview=out HEAD..HEAD >out 2>err &&
	test_must_be_empty out &&
	test_grep "separate from stdout" err &&
	test_expect_code 2 git-po-helper check-commits --markdown-preview=err HEAD..HEAD >out 2>err &&
	test_must_be_empty out &&
	test_grep "separate from stderr" err
'

test_expect_success 'unnumbered reports end in the same result' '
	for options in "--pot-file=no" "--policy=generic" "--pot-file=no -- po"
	do
		git-po-helper check-commits --markdown-preview=preview.md HEAD..HEAD $options >out 2>&1 &&
		test "$(tail -n 1 out)" = "✅ Result: PASSED" &&
		test "$(tail -n 1 preview.md)" = "✅ Result: PASSED" || return 1
	done &&
	echo stale >preview.md &&
	test_expect_code 2 git-po-helper check-commits --markdown-preview=preview.md --pot-file=invalid HEAD..HEAD >stdout 2>out &&
	test_must_be_empty stdout &&
	test_grep ! "stale" preview.md &&
	test "$(tail -n 1 out)" = "❌ Result: INCOMPLETE" &&
	test "$(tail -n 1 preview.md)" = "❌ Result: INCOMPLETE" &&
	git-po-helper check-commits -q --markdown-preview=preview.md HEAD..HEAD >out 2>&1 &&
	test_must_be_empty preview.md &&
	test_must_be_empty out
'

test_expect_success 'setup failures leave stdout empty and refresh the preview' '
	mkdir outside &&
	(
		cd outside &&
		test_expect_code 2 env GIT_DIR="$PWD/missing.git" git-po-helper check-commits \
			--markdown-preview=preview.md HEAD >out 2>err &&
		test_must_be_empty out &&
		test_grep -E "requires a git repository|not a git repository" err &&
		test_grep -E "requires a git repository|not a git repository" preview.md &&
		test "$(tail -n 1 preview.md)" = "❌ Result: INCOMPLETE"
	)
'

test_expect_success 'tool failures use stderr and remain in Markdown previews' '
	mkdir bin &&
	write_script bin/msgfmt <<-EOF &&
	echo "backend unavailable" >&2
	exit 2
	EOF
	for format in text markdown
	do
		test_expect_code 2 env PATH="$PWD/bin:$PATH" git-po-helper check-commits \
			--format="$format" --markdown-preview=preview.md --pot-file=no HEAD^..HEAD >out 2>err &&
		test_grep "backend unavailable" err &&
		test_grep ! "backend unavailable" out &&
		test_grep "backend unavailable" preview.md &&
		test "$(tail -n 1 out)" = "❌ Result: INCOMPLETE" &&
		test "$(tail -n 1 preview.md)" = "❌ Result: INCOMPLETE" || return 1
	done
'

test_done
