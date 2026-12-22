package util

import (
	"reflect"
	"testing"
)

func TestCDirectives(t *testing.T) {
	for _, tc := range []struct {
		value string
		types []string
	}{
		{"plain", []string{}},
		{"%zu%%%ld%lli%m", []string{"%zu", "", "%ld", "%lld", ""}},
		{"%+08.3i%#x%hho%hd%jn%tp", []string{"%d", "%u", "%hhu", "%hd", "%jn", "%p"}},
		{"%.s%lc%S%g%LA", []string{"%s", "%lc", "%ls", "%f", "%Lf"}},
		{"%<PRIuMAX>%04<PRIx32>%<PRIdPTR>", []string{"%ju", "%32u", "%PTRd"}},
		{"%w16u%wf8d%qd%Zu", []string{"%LEAST16u", "%FAST8d", "%lld", "%zu"}},
	} {
		dirs, unknown := cDirectives(tc.value)
		if dirs == nil || unknown != "" || len(dirs) != len(tc.types) {
			t.Fatalf("%q: %+v %q", tc.value, dirs, unknown)
		}
		for i, d := range dirs {
			if d.typ != tc.types[i] {
				t.Errorf("%q: directive %d = %q, want %q", tc.value, i, d.typ, tc.types[i])
			}
		}
	}
	got, _ := cDirectives("文%% %zu%d")
	if !reflect.DeepEqual(got, []cDirective{{3, 5, "", 0, nil}, {6, 9, "%zu", 0, nil}, {9, 11, "%d", 0, nil}}) {
		t.Error(got)
	}
}

func TestCUnusableSource(t *testing.T) {
	for value, want := range map[string]string{
		"%d%": "", "%hs": "", "%1%": "", "%<PRIu>": "", "%d %08Q %Y": "%08Q", "%文": "%文",
	} {
		if got, unknown := cDirectives(value); got != nil || unknown != want {
			t.Errorf("%q: %+v %q", value, got, unknown)
		}
	}
}

func TestCArgumentPositions(t *testing.T) {
	c, _ := NewFormatCoverage("1.1")
	p := argumentParsers{"c": parseCArguments}
	for _, tc := range []struct {
		value, reason string
		position      int
	}{
		{"%2$d %1$s", "", 0},
		{"%2$i %% %01$s %2$d", "", 0},
		{"%1$m%s %08d", "", 0},
		{"%1$% %2$d %1$s", "", 0},
		{"%1$% %2$s %1$s", "type", 2},
		{"%2$s %1$s", "type", 2},
		{"%1$s %3$d", "argument numbering gap", 2},
		{"%2147483647$s", "argument numbering gap", 1},
		{"%1$s %d", "mixed argument numbering", 0},
		{"%s %2$d", "mixed argument numbering", 2},
		{"%1$s %1$d", "conflicting argument types", 1},
		{"%0$s", "invalid msgstr", 0},
		{"%9999999999999999999999$s", "invalid msgstr", 0},
	} {
		data := "#, c-format\n" + `msgid "%s %d" msgstr "` + tc.value + `"`
		a := (msgfmtResult{status: CheckPassed}).assessPo("fr.po", "", []byte(data), nil, func(entries []decodedPoEntry, out *FormatFindings) {
			p.check("fr", c, entries, pluralDistribution{}, out)
		})
		got := a.findings.items
		if tc.reason == "" {
			if len(got) != 0 || a.status != CheckPassed {
				t.Errorf("%q: %+v", tc.value, got)
			}
		} else if len(got) != 1 || a.status != CheckFailed || got[0].Reason != tc.reason || got[0].Argument != tc.position {
			t.Errorf("%q: %+v", tc.value, got)
		}
	}
}

func TestCStarArguments(t *testing.T) {
	for _, value := range []string{"%*.*s", "%3$*1$.*2$s", "%3$*2$.*1$s", "%d %.*s", "%*m %d %s", "%1$d %3$.*2$s"} {
		want := formatArguments{{position: 1}: "%d", {position: 2}: "%d", {position: 3}: "%s"}
		got, issue := parseCArguments(value)
		if issue != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v %+v", value, got, issue)
		}
	}
	for value, reason := range map[string]string{
		"%1$*s":   "mixed argument numbering",
		"%.*1$s":  "mixed argument numbering",
		"%1$*1$s": "conflicting argument types",
		"%3$*1$s": "argument numbering gap",
	} {
		if got, issue := parseCArguments(value); got != nil || issue == nil || issue.reason != reason {
			t.Errorf("%q: %v %+v", value, got, issue)
		}
	}
	for _, value := range []string{"%*0$d", "%*2s", "%.*2s", "%**s", "%*$d", "%.*999999999999999999999999$d"} {
		if got, issue := parseCArguments(value); got != nil || issue != nil {
			t.Errorf("%q: %v %+v", value, got, issue)
		}
	}
}

func TestCFormatAssessment(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n!=1);\\n\"\n\n#, c-format\n"
	const plural = `msgid "One file" msgid_plural "%d files" msgstr[0] `
	for _, tc := range []struct {
		entry, reason string
		arg, form     int
		status        CheckResult
	}{
		{`msgid "%*.*s" msgstr "%3$*1$.*2$s"`, "", 0, 0, CheckPassed},
		{`msgid "x %d" msgstr "%*%"`, "", 0, 0, CheckPassed},
		{`msgid "x %d" msgstr "%.*%"`, "", 0, 0, CheckPassed},
		{`msgid "x %d" msgstr "%*1$%"`, "", 0, 0, CheckPassed},
		{`msgid "x %*%" msgstr "x %%"`, "missing", 1, 0, CheckFailed},
		{`msgid "x %*.*%" msgstr "x %*%"`, "missing", 2, 0, CheckFailed},
		{`msgid "%*d" msgstr "%d"`, "missing", 2, 0, CheckFailed},
		{`msgid "%1$*2$s" msgstr "%s"`, "missing", 2, 0, CheckFailed},
		{`msgid "%.*Q" msgstr "%s"`, "unsupported directive in msgid", 0, 0, CheckPassed},
		{`msgid "%*s" msgstr "%Q %Q"`, "unsupported directive in msgstr", 0, 0, CheckPassed},
		{plural + `"One" msgstr[1] "%d files"`, "", 0, 0, CheckPassed},
		{plural + `"One" msgstr[1] "Many"`, "missing", 1, 1, CheckFailed},
		{plural + `"One %s" msgstr[1] "%d files"`, "type", 1, 0, CheckFailed},
	} {
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(header+tc.entry))
		got := a.findings.Ordered()
		if a.status != tc.status || (tc.reason == "" && len(got) != 0) ||
			(tc.reason != "" && (len(got) != 1 || got[0].Family != "c" || got[0].Reason != tc.reason || got[0].Argument != tc.arg || got[0].Form != tc.form)) {
			t.Errorf("%s: %v %+v", tc.entry, a.status, got)
		}
	}
}
