package util

import (
	"reflect"
	"testing"
)

func TestShellFormatAssessment(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n!=1);\\n\"\n\n"
	const plural = `msgid "one" msgid_plural "$n files" msgstr[0] "one" msgstr[1] `
	for _, tc := range []struct {
		entry, reason, variable string
		form                    int
	}{
		{`msgid "$foo$_n2" msgstr "${_n2}${foo}bar$foo文"`, "", "", 0},
		{`msgid "$foo$foo" msgstr "\\$foo"`, "", "", 0},
		{`msgid "'$foo'" msgstr "none"`, "missing", "foo", 0},
		{`msgid "plain" msgstr "\\$foobar"`, "extra", "foobar", 0},
		{`msgid "$foo" msgstr "$foo $"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "$$"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "${foo"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "${}"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "$1"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "$中文"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "$bar ${x:-$y}"`, "invalid msgstr", "", 0},
		{`msgid "$foo" msgstr "$bar $(echo $bad)"`, "invalid msgstr", "", 0},
		{`msgid "$foo $$" msgstr "$bar"`, "", "", 0},
		{plural + `"files"`, "missing", "n", 1},
	} {
		s := checkSession{invocation: new(CheckInvocation)}
		data := header + "#, sh-format\n" + tc.entry
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(data))
		got := a.findings.Ordered()
		if tc.reason == "" {
			if a.status != CheckPassed || len(got) != 0 {
				t.Errorf("%s: %v %+v", tc.entry, a.status, got)
			}
			continue
		}
		if a.status != CheckFailed || len(got) != 1 || got[0].Family != "sh" || got[0].Reason != tc.reason || got[0].Variable != tc.variable || got[0].Form != tc.form {
			t.Errorf("%s: %v %+v", tc.entry, a.status, got)
		}
	}
}

func TestShellFormatRename(t *testing.T) {
	for _, flag := range []string{"#, sh-format", "#= sh-format", "#, possible-sh-format", "#= possible-sh-format"} {
		s := checkSession{invocation: new(CheckInvocation)}
		data := flag + "\nmsgid \"$name\"\nmsgstr \"${Name}\"\n"
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(data))
		got := a.findings.Ordered()
		reasons := map[string]string{}
		for _, f := range got {
			reasons[f.Variable] = f.Reason
		}
		if a.status != CheckFailed || len(got) != 2 || reasons["name"] != "missing" || reasons["Name"] != "extra" {
			t.Errorf("%s: %v %+v", flag, a.status, got)
		}
	}
}

func TestShellNativeAssessment(t *testing.T) {
	const data = "#, sh-format\nmsgid \"$name\"\nmsgstr \"plain\"\n"
	const line = "<stdin>:3: a format specification for argument 'name' doesn't exist in 'msgstr'"
	r := msgfmtResult{input: "<stdin>", status: CheckFailed, lines: []msgfmtLine{{msgfmtDiagnostic, line}}}
	s := checkSession{invocation: new(CheckInvocation)}
	a := s.assessFormats(r, &FileRevision{File: "fr.po"}, "fr", []byte(data))
	got := a.findings.Ordered()
	if a.status != CheckFailed || len(a.native.lines) != 0 || len(got) != 1 || !reflect.DeepEqual(got[0].NativeDetails, []string{line}) {
		t.Fatalf("assessment = %+v", a)
	}
}
