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
		strings.Count(out, "Language") != 1 || !strings.Contains(headers, "missing Language [msgfmt, Git]") ||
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
