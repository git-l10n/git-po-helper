package util

import "testing"

func TestManpageLiterals(t *testing.T) {
	const grep = "allow calling of grep(1) (ignored by this build)"
	for _, tc := range []struct{ locale, source, target, want string }{
		{"it", grep, "consenti", `literal.manpage: expected "grep(1)", found ""`},
		{"it", grep, "consenti di chiamare grep(1) (ignorato in questa build)", ""},
		{"ga", grep, "cead a ghlaoch grep (1) (neamhaird ag an tógáil seo)", ""},
		{"ga", "See git-pull(1) for details.", "Féach git-pull (1) le haghaidh sonraí.", ""},
		{"ga", "<rev-opts> are documented in git-rev-list(1)", "<rev-opts>iad doiciméadaithe i git-rev-list (1)", ""},
		{"zh_CN", "See git-pull(1)", "参见 git-push(1)。", `literal.manpage: expected "git-pull(1)", found "git-push(1)"`},
		{"fr", "git-config(1)", "git-config(5)", `literal.manpage: expected "git-config(1)", found "git-config(5)"`},
		{"fr", "git-pull(1) and grep(1)", "grep(1) et git-pull(1)", ""},
		{"fr", "grep(1) and grep(1)", "grep(1)", `literal.manpage: expected "grep(1)", found ""`},
		{"fr", "printf() and foo(1)", "printf() et foo(2)", ""},
	} {
		msgs, _ := checkTyposInPoEntry(tc.locale, tc.source, tc.target)
		assertTypoDiagnostic(t, msgs, tc.want)
		if tc.want != "" && len(msgs) != 4 {
			t.Errorf("%s: expected one diagnostic, got %q", tc.source, msgs)
		}
	}
}

func TestManpagePlural(t *testing.T) {
	po := &GettextPO{Entries: []GettextEntry{{
		MsgID: "one grep(1)", MsgIDPlural: "many\\ngit-pull(1)",
		MsgStr: []string{"un grep (1)", "plusieurs\\ngit-push(1)"},
	}}}
	msgs, _ := checkTyposInPo("fr", po)
	assertTypoDiagnostic(t, msgs, `literal.manpage: expected "git-pull(1)", found "git-push(1)"`)
}
