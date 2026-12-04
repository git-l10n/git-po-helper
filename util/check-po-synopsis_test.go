package util

import (
	"strings"
	"testing"
)

func TestAuditedLiteralRegressions(t *testing.T) {
	const pipe = "git log --pretty=short | git shortlog [<options>]"
	const merge = "git merge-base [-a | --all] <commit> <commit>..."
	const revision = "git range-diff [<options>] <old-tip>...<new-tip>"
	const call = "parse_one_signature() returned unknown hash algo"
	const comma = "Use --value=<pattern>, then retry"
	for _, tc := range []struct{ locale, src, dst, finding string }{
		{"sv", revision, "git range-diff [<flaggor>] <gammal-bas>..<ny-ända>", "revision range separator"},
		{"sv", revision, "git range-diff [<flaggor>] <gammal-bas>...<ny-ända>", ""},
		{"bg", revision, "git range-diff [ОПЦИЯ…] СТАР_ВРЪХ...НОВ_ВРЪХ", ""},
		{"zh_TW", pipe, "git log --pretty=short && git shortlog [<選項>]", "shell pipe"},
		{"zh_TW", pipe, "git log --pretty=short git shortlog [<選項>]", "shell pipe"},
		{"zh_TW", pipe, "git log --pretty=short|git shortlog [<選項>]", ""},
		{"zh_TW", merge, "git merge-base [-a | --all] <提交>...", "required command operand"},
		{"zh_TW", merge, "git merge-base [-a | --all] <提交> <提交>…", ""},
		{"zh_TW", call, "parse_one_signature( 回傳了未知的雜湊演算法", "function-parens"},
		{"zh_TW", call, "parse_one_signature(x) 回傳了未知的雜湊演算法", "function-parens"},
		{"zh_TW", call, "parse_one_signature ( ) 回傳了未知的雜湊演算法", ""},
		{"zh_TW", comma, "請使用 --value=<pattern>，再重試", ""},
		{"zh_TW", comma, "請使用 --valu=<pattern>，再重試", "mismatched patterns"},
		{"zh_TW", "git example --value=<pattern>, then retry", "git example --value=<pattern>，then retry", "mismatched patterns"},
		{"zh_TW", "Run 'git log --value=<pattern>, then retry'", "執行 'git log --value=<pattern>，then retry'", "mismatched patterns"},
		{"zh_TW", "Use --value=<pattern>, then retry", "請使用 '--value=<pattern>，' 再重試", "mismatched patterns"},
		{"zh_TW", "Use --value=<pattern>,<other>, then retry", "請使用 --value=<pattern><other>，再重試", "mismatched patterns"},
	} {
		msgs, ok := checkTyposInPoEntry(tc.locale, tc.src, tc.dst)
		if ok != (tc.finding == "") || !ok && !strings.Contains(strings.Join(msgs, "\n"), tc.finding) {
			t.Errorf("%q -> %q: %v", tc.src, tc.dst, msgs)
		}
	}
}

func TestSynopsisRequiresMatchingCommandsAndRoles(t *testing.T) {
	for _, tc := range []struct{ src, dst string }{
		{"Use git log | git shortlog", "Use git log and git shortlog"},
		{"git log | git shortlog", "git log && git status"},
		{"git range-diff [<options>] <old>...<new>", "git range-diff <base> <old> <new>"},
		{"git merge-base <commit> <commit>...", "git merge-base <first> <additional>..."},
		{"git merge-base <base> <commit>...", "git merge-base <commit>..."},
		{"git merge-base <commit> <commit>...", "git show <commit>..."},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		if got := compareTypoFields(form, synopsisFields(form), nil); len(got) != 0 {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}
