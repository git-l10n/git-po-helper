package util

import (
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestHeaderReportMixedLevels(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	const path = "po/zh_CN.po"
	a := poAssessment{native: msgfmtResult{input: path, status: CheckFailed, lines: []msgfmtLine{
		{msgfmtDiagnostic, path + ":2: warning: header field 'Last-Translator' missing in header"},
		{msgfmtDiagnostic, path + ":2: warning: header field 'Language' missing in header"},
		{msgfmtDiagnostic, path + ":8:3: warning: unrelated warning"},
		{msgfmtDiagnostic, path + ":9: syntax error"},
		{msgfmtSummary, "msgfmt: found 1 fatal error"},
		{msgfmtStatistics, "1 translated message."},
	}}}
	a.checkGitHeader(path, "", []byte(`msgid ""
msgstr ""
"Project-Id-Version: Gitly\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"
`), nil)
	report := func() { a.report("[zh_CN.po]") }
	out := adviceOutput(t, report)
	headers, syntax, ok := strings.Cut(out, "Syntax check with msgfmt")
	if !ok || strings.Count(out, "PO header") != 1 || strings.Contains(out, "PO format compatibility") ||
		strings.Count(out, "Language") != 1 || !strings.Contains(headers, "[po/zh_CN.po:2]  header.language missing Language [msgfmt, Git]") ||
		!strings.Contains(syntax, "[zh_CN.po:8]  column 3: warning: unrelated warning") ||
		!strings.Contains(syntax, "[zh_CN.po:9]  syntax error") ||
		!strings.Contains(headers, "Gitly\" [Git]") || strings.Count(headers, "ERROR") != 2 ||
		!strings.Contains(headers, "WARNING [po/zh_CN.po:2]  header field 'Last-Translator' missing in header [msgfmt]") ||
		strings.Count(syntax, "WARNING") != 1 || strings.Count(syntax, "ERROR") != 2 ||
		!strings.Contains(syntax, "INFO") || !strings.Contains(syntax, "syntax error") {
		t.Fatal(out)
	}
	log.SetLevel(log.ErrorLevel)
	if out := adviceOutput(t, report); strings.Contains(out, "warning") || strings.Contains(out, "Last-Translator") ||
		!strings.Contains(out, "missing Language") || !strings.Contains(out, "syntax error") {
		t.Fatal(out)
	}
	log.SetLevel(log.DebugLevel)
	if out := adviceOutput(t, report); strings.Count(out, "msgfmt, Git") != 1 || strings.Count(out, "missing Language") != 1 {
		t.Fatal(out)
	}
}

func TestHeaderReportNativeOnly(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	a := poAssessment{native: msgfmtResult{input: "<stdin>", status: CheckPassed, lines: []msgfmtLine{
		{msgfmtDiagnostic, "/usr/bin/msgfmt: <stdin>: warning: PO file header missing or invalid"},
		{msgfmtDiagnostic, "                 warning: charset conversion will not work"},
	}}}
	out := adviceOutput(t, func() { a.report("[fr.po]") })
	if strings.Contains(out, "Syntax check") || strings.Count(out, "WARNING") != 1 ||
		!strings.Contains(out, "PO header") || !strings.Contains(out, "charset conversion will not work [msgfmt]") {
		t.Fatal(out)
	}
}

func TestHeaderReportMatchesOnlyHeaderPosition(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	const warning = ": warning: header field 'Project-Id-Version' still has the initial default value"
	a := poAssessment{native: msgfmtResult{input: "a:b.po", status: CheckPassed, lines: []msgfmtLine{
		{msgfmtDiagnostic, "a:b.po:2" + warning},
		{msgfmtDiagnostic, "a:b.po:7" + warning},
	}}}
	a.checkGitHeader("fr.po", "", []byte(`msgid ""
msgstr ""
"Project-Id-Version: PACKAGE VERSION\n"
"Language: fr\n"
"Content-Transfer-Encoding: 8bit\n"
"Content-Type: text/plain; charset=UTF-8\n"
`), nil)
	out := adviceOutput(t, func() { a.report("[fr.po]") })
	if strings.Count(out, "initial default value") != 1 || !strings.Contains(out, "WARNING [fr.po:7]") ||
		!strings.Contains(out, "PACKAGE VERSION\" [msgfmt, Git]") || a.status != CheckFailed {
		t.Fatal(out)
	}
}

func TestHeaderReportPlural(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	const invalid = "invalid plural expression"
	const zero = "plural expression can produce division by zero"
	const suggestion = "Try using the following, valid for French:"
	const formula = `"Plural-Forms: nplurals=2; plural=(n > 1);\n"`
	const header = `msgid ""
msgstr ""
"Plural-Forms: nplurals=2; plural=bogus;\n"
`
	for _, tc := range []struct {
		message                   string
		expression                string
		suggest, duplicate, merge bool
	}{
		{"fr.po:2: " + invalid, "bogus", true, false, true},
		{"fr.po:2: " + invalid, "bogus", false, false, true},
		{"fr.po:2: " + zero, "(n / 0)", false, false, true},
		{"fr.po:2: " + zero, "bogus", false, false, false},
		{"fr.po:3: " + invalid, "bogus", true, false, false},
		{"fr.po: " + invalid, "bogus", false, false, false},
		{"fr.po:2: " + invalid, "bogus", false, true, false},
		{"fr.po:2: " + invalid + " (unknown)", "bogus", false, false, false},
	} {
		lines := []msgfmtLine{{msgfmtDiagnostic, tc.message}}
		if tc.suggest {
			lines = append(lines, msgfmtLine{msgfmtDiagnostic, "         " + suggestion}, msgfmtLine{msgfmtDiagnostic, "         " + formula})
		}
		lines = append(lines, msgfmtLine{msgfmtDiagnostic, "fr.po:8: warning: body warning"}, msgfmtLine{msgfmtDiagnostic, "fr.po:9: syntax error"})
		data := strings.Replace(header, "bogus", tc.expression, 1)
		if tc.duplicate {
			data += "\n" + header
		}
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{input: "fr.po", status: CheckFailed, lines: lines}, &FileRevision{File: "fr.po"}, "fr", []byte(data))
		report := func() { a.report("[fr.po]") }
		log.SetLevel(log.InfoLevel)
		out := adviceOutput(t, report)
		h, body, ok := strings.Cut(out, "Syntax check with msgfmt")
		if a.status != CheckFailed || !ok || strings.Count(body, "WARNING") != 1 || strings.Count(body, "ERROR") != 1 ||
			!strings.Contains(body, "body warning") || !strings.Contains(body, "syntax error") ||
			strings.Contains(h, "[Go, msgfmt") != tc.merge || tc.merge && strings.Count(h, "ERROR") != 1 ||
			!tc.merge && (!strings.Contains(h, "[msgfmt]") || !strings.Contains(h, strings.SplitN(tc.message, ": ", 2)[1])) {
			t.Errorf("%s: %s", tc.message, out)
		}
		log.SetLevel(log.DebugLevel)
		out = adviceOutput(t, report)
		if tc.merge && (!strings.Contains(out, "Rule: format.plural") || !strings.Contains(out, "msgfmt: "+tc.message)) ||
			strings.Contains(out, suggestion) != tc.suggest || tc.suggest && !strings.Contains(out, formula) {
			t.Errorf("%s: %s", tc.message, out)
		}
	}
}
