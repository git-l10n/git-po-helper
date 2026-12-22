package util

import (
	"reflect"
	"testing"
)

// Cases checked against GNU msgfmt --check-format with perl-format.
// C rejects mixed numbering and lacks the vector flag and %D/%O/%U.
func TestPerlArguments(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  []perlArgument
	}{
		{"plain %% %5% %1$%", []perlArgument{}},
		{"%2$d %s %2$i %% %d", []perlArgument{{2, "%d"}, {1, "%s"}, {2, "%d"}, {2, "%d"}}},
		{"%D%O%U%Vd", []perlArgument{{1, "%Vd"}, {2, "%Vu"}, {3, "%Vu"}, {4, "%Vd"}}},
		{"%hs%lc%hp%ln", []perlArgument{{1, "%s"}, {2, "%c"}, {3, "%p"}, {4, "%ln"}}},
		{"%I32d%I64x%qf%Vg", []perlArgument{{1, "%d"}, {2, "%llu"}, {3, "%llf"}, {4, "%Vf"}}},
		{"%3$*1$.*2$s", []perlArgument{{1, "%d"}, {2, "%d"}, {3, "%s"}}},
		{"%*2$s%.*f", []perlArgument{{2, "%d"}, {1, "%s"}, {2, "%d"}, {3, "%f"}}},
		{"%*v*.*X", []perlArgument{{1, "%v"}, {2, "%v"}, {3, "%d"}, {4, "%d"}}},
		{"%3$*1$v*2$d", []perlArgument{{1, "%v"}, {3, "%v"}, {2, "%d"}}},
		{"%#0v5.2d%*%", []perlArgument{{1, "%v"}, {2, "%d"}}},
	} {
		got, unknown := perlArguments(tc.value)
		if unknown != "" || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %v %q, want %v", tc.value, got, unknown, tc.want)
		}
	}
}

func TestPerlUnusableSource(t *testing.T) {
	for value, want := range map[string]string{
		"%d%": "", "%0$s": "", "%01$s": "", "%*2d": "", "%lf": "",
		"%999999999999999999999$s": "", "%d %08Q %Y": "%08Q",
		"%m": "%m", "%a": "%a", "%v文": "%v文",
	} {
		if got, unknown := perlArguments(value); got != nil || unknown != want {
			t.Errorf("%q: %v %q", value, got, unknown)
		}
	}
}

func TestPerlFormatAssessment(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n!=1);\\n\"\n\n#, perl-format\n"
	const plural = `msgid "one" msgid_plural "%s %d" msgstr[0] `
	for _, tc := range []struct {
		entry, reason string
		arg, form     int
		status        CheckResult
	}{
		{`msgid "%s %d" msgstr "%2$i %s %2$d"`, "", 0, 0, CheckPassed},
		{`msgid "%1$s %1$s" msgstr "%s"`, "", 0, 0, CheckPassed},
		{`msgid "%2$s" msgstr "%2$s"`, "", 0, 0, CheckPassed},
		{`msgid "%*.*s" msgstr "%3$*2$.*1$s"`, "", 0, 0, CheckPassed},
		{`msgid "%d" msgstr "%1$*1$.*1$d"`, "", 0, 0, CheckPassed},
		{`msgid "%s" msgstr "%1$*1$s"`, "conflicting argument types", 1, 0, CheckFailed},
		{`msgid "%s" msgstr "%1$s %d"`, "conflicting argument types", 1, 0, CheckFailed},
		{`msgid "%1$s %d" msgstr "%d"`, "", 0, 0, CheckPassed},
		{`msgid "%1$.*2$s" msgstr "%s"`, "missing", 2, 0, CheckFailed},
		{`msgid "%s" msgstr "%d"`, "type", 1, 0, CheckFailed},
		{`msgid "%s" msgstr "%"`, "invalid msgstr", 0, 0, CheckFailed},
		{`msgid "%s" msgstr "%Q %Q"`, "unsupported directive in msgstr", 0, 0, CheckPassed},
		{`msgid "%Q" msgstr "%d"`, "unsupported directive in msgid", 0, 0, CheckPassed},
		{plural + `"%s" msgstr[1] "%s %d"`, "", 0, 0, CheckPassed},
		{plural + `"%2$d" msgstr[1] "%s %d"`, "", 0, 0, CheckPassed},
		{plural + `"one" msgstr[1] "%2$d"`, "missing", 1, 1, CheckFailed},
		{plural + `"%d" msgstr[1] "%s %d"`, "type", 1, 0, CheckFailed},
		{plural + `"%3$s" msgstr[1] "%s %d"`, "extra", 3, 0, CheckFailed},
	} {
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(header+tc.entry))
		got := a.findings.Ordered()
		if a.status != tc.status || (tc.reason == "" && len(got) != 0) ||
			(tc.reason != "" && (len(got) != 1 || got[0].Family != "perl" || got[0].Reason != tc.reason || got[0].Argument != tc.arg || got[0].Form != tc.form)) {
			t.Errorf("%s: %v %+v", tc.entry, a.status, got)
		}
	}
}

func TestPerlNativeAssessment(t *testing.T) {
	const data = "#, perl-format\nmsgid \"%s\"\nmsgstr \"%d\"\n"
	const line = "<stdin>:3: format specifications in 'msgid' and 'msgstr' for argument 1 are not the same"
	r := msgfmtResult{input: "<stdin>", status: CheckFailed, lines: []msgfmtLine{{msgfmtDiagnostic, line}}}
	s := checkSession{invocation: new(CheckInvocation)}
	a := s.assessFormats(r, &FileRevision{File: "fr.po"}, "fr", []byte(data))
	got := a.findings.Ordered()
	if a.status != CheckFailed || len(a.native.lines) != 0 || len(got) != 1 || !reflect.DeepEqual(got[0].NativeDetails, []string{line}) {
		t.Fatalf("assessment = %+v", a)
	}
}
