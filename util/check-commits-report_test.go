package util

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

func TestCommitDiagnosticIcons(t *testing.T) {
	old := ReportSeverityIcons
	t.Cleanup(func() { ReportSeverityIcons = old })
	ReportSeverityIcons = true
	for _, level := range []log.Level{log.WarnLevel, log.ErrorLevel} {
		icon := sectionIcon(level)
		items := []diagnostic{{Message: "one"}, {Message: "two"}}
		out := adviceOutput(t, func() {
			reportDiagnostics("Group", level, reportAlways, "", items)
		})
		if !strings.Contains(out, icon+" Group") || strings.Count(out, icon) != 1 {
			t.Fatalf("expected only the title to have an icon: %s", out)
		}
		out = adviceOutput(t, func() {
			reportDiagnostics("", level, reportAlways, "", items)
		})
		if strings.Count(out, icon+" "+strings.ToUpper(level.String())) != len(items) {
			t.Fatalf("expected icons on standalone findings: %s", out)
		}
	}
}

func TestRangeReport(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	defer log.SetOutput(log.StandardLogger().Out)
	var out bytes.Buffer
	log.SetOutput(&out)
	log.SetLevel(log.InfoLevel)
	r := newRangeReport()
	r.review("po/README.md", "history", "a", "review")
	r.review("po/README.md", "history", "a", "review")
	r.review("po/README.md", "final", "b", "review")
	d := &translationDelta{lost: 6, nowSource: 6, newFuzzy: 6}
	d.after.states[translationFuzzy] = 6
	for i := 1; i <= 6; i++ {
		for _, rule := range []string{"translation.now-source", "translation.new-fuzzy", "translation.lost"} {
			d.findings = append(d.findings, translationChange{rule: rule, beforeLine: i, afterLine: i + 1})
		}
	}
	tasks := map[string]*regressionTask{
		"po/fr.po": {delta: d},
		"po/it.po": {delta: &translationDelta{currentOnly: true}},
		"po/de.po": {oldOID: "old", delta: &translationDelta{currentOnly: true, unavailable: "missing blob"}},
		"po/es.po": {},
	}
	p := &prCoverage{session: &checkSession{regressions: tasks}}
	diagnostics := adviceOutput(t, func() { r.finish(p, 0, "final paths: unknown", CheckError) })
	for _, label := range []string{"ERROR — Lost", "WARNING — New-fuzzy", "WARNING — Now-source"} {
		if strings.Count(out.String(), label) != 1 {
			t.Errorf("expected one explanation for %s in %s", label, out.String())
		}
	}
	for _, want := range []string{"Files requiring review", "fr (head): fuzzy=6", "es: comparison unavailable", "❌ Result: INCOMPLETE", "6 lost, 6 new-fuzzy, 6 now-source"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	flat := strings.Join(strings.Fields(strings.ReplaceAll(out.String(), "|", " ")), " ")
	if !strings.Contains(flat, "`po/README.md` 1 Yes review") {
		t.Errorf("review counts should use distinct commits: %s", flat)
	}
	for _, want := range []string{"de 0 ? 0 - - - -", "it 0 new 0 - - - -"} {
		if !strings.Contains(flat, want) {
			t.Errorf("missing %q in %s", want, flat)
		}
	}
	body := out.String() + diagnostics
	if strings.Count(body, "- (base):") != 16 || strings.Count(body, "Use `-v`") != 2 || strings.Index(body, "translation.new-fuzzy") < strings.Index(body, "translation.lost") || !strings.Contains(body, "1 more translation.new-fuzzy") || !strings.Contains(body, "1 more translation.now-source") {
		t.Fatalf("unexpected diagnostics:\n%s", body)
	}
}

func TestSharedPatternFix(t *testing.T) {
	items := []diagnostic{
		{Details: []diagnosticDetail{{"Source", []string{"hello"}}, {"Fix", []string{"one"}}}},
		{Details: []diagnosticDetail{{"Fix", []string{"two"}}}},
	}
	if sharedPatternFix(items) != nil || len(items[0].Details) != 2 {
		t.Fatal("different fixes must remain with their findings")
	}
	items[1].Details[0].Lines[0] = "one"
	fix := sharedPatternFix(items)
	if len(fix) != 1 || fix[0].Lines[0] != "one" || len(items[0].Details) != 1 || len(items[1].Details) != 0 {
		t.Fatal("only the repeated fix should move")
	}
}

func TestRangeWarningStatus(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	defer log.SetOutput(log.StandardLogger().Out)
	log.SetLevel(log.InfoLevel)
	var out bytes.Buffer
	log.SetOutput(&out)
	inv := &CheckInvocation{}
	p := &prCoverage{session: &checkSession{invocation: inv}}
	for _, tc := range []struct {
		level  log.Level
		result CheckResult
		status string
	}{
		{log.WarnLevel, CheckPassed, "✅ Result: PASSED WITH WARNINGS"},
		{log.InfoLevel, CheckPassed, "✅ Result: PASSED"},
		{log.WarnLevel, CheckFailed, "❌ Result: FAILED"},
		{log.WarnLevel, CheckError, "❌ Result: INCOMPLETE"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			defer inv.trackWarnings()()
			out.Reset()
			adviceOutput(t, func() {
				reportDiagnostics("Group", tc.level, reportAlways, "", []diagnostic{{Message: "WARNING\n✅ Result: PASSED WITH WARNINGS"}})
			})
			r := newRangeReport()
			r.preview = new(MarkdownPreview)
			r.finish(p, 0, "unknown", tc.result)
			if !strings.HasSuffix(r.preview.String(), "\n"+tc.status+"\n") || strings.Count(r.preview.String(), "Result:") != 1 {
				t.Fatal(r.preview.String())
			}
			if !strings.HasSuffix(out.String(), "\n"+tc.status+"\n") {
				t.Fatal(out.String())
			}
		})
	}
}

func TestPreviewRenderDestinations(t *testing.T) {
	defer log.SetOutput(log.StandardLogger().Out)
	var main bytes.Buffer
	log.SetOutput(&main)
	inv := &CheckInvocation{MarkdownPreview: new(MarkdownPreview)}
	defer inv.trackWarnings()()
	p := inv.MarkdownPreview
	p.begin()
	renderRange(func(out io.Writer, _ reportFormat) { io.WriteString(out, "section\n") })
	log.StandardLogger().Out.Write([]byte(ReportLogMessage("INFO: ", "@team") + "\n"))
	p.setSummary(2, "")
	p.finish("result")
	if !strings.HasPrefix(p.String(), "section\nINFO: `@team`\n") || strings.Count(main.String(), "section") != 1 {
		t.Fatalf("main=%q preview=%q", main.String(), p.String())
	}
}

func TestCheckReportScope(t *testing.T) {
	logger := log.StandardLogger()
	var stderr bytes.Buffer
	defer log.SetOutput(logger.Out)
	log.SetOutput(&stderr)
	outer := &CheckInvocation{ReportFormat: "text", MarkdownPreview: new(MarkdownPreview)}
	defer outer.beginCheck()()
	outer.startReport()
	defer outer.stopReport()
	setReportColors(true)
	NoteReportLevel(log.WarnLevel)
	formatter := logger.Formatter

	direct := &CheckInvocation{ReportFormat: "markdown"}
	for range 2 {
		func() {
			defer direct.beginCheck()()
			if direct.hasWarnings.Load() || activePreview() != nil || logger.Out != &stderr {
				t.Fatal("inherited parent report state")
			}
			for _, result := range []CheckResult{CheckPassed, CheckFailed, CheckError} {
				if got := outputFor(result); got.Writer != os.Stderr || got.terminal != os.Stderr {
					t.Fatal("setup diagnostics must use stderr before the report starts")
				}
			}
			setReportColors(true)
			if colorReset != "" {
				t.Fatal("terminal Markdown must be colorless")
			}
			NoteReportLevel(log.WarnLevel)
			log.SetFormatter(new(log.JSONFormatter))
		}()
		if got := direct.CheckPo("invalid", ""); got != CheckError || direct.hasWarnings.Load() {
			t.Fatal("invalid policy must exit without retaining stale warnings")
		}
		if logger.Out != outer.stdout || logger.Formatter != formatter || !outer.hasWarnings.Load() ||
			activePreview() != outer.MarkdownPreview || colorReset == "" || markdownPrimary() {
			t.Fatal("parent report not restored on early exit")
		}
	}
	setReportColors(false)
	if colorReset != "" || !strings.Contains(stderr.String(), "unknown check-po policy") {
		t.Fatal("expected plain redirected text and setup error on diagnostic stream")
	}
}

func TestCommitReportRestoresOutput(t *testing.T) {
	defer log.SetOutput(log.StandardLogger().Out)
	var original bytes.Buffer
	log.SetOutput(&original)
	inv := &CheckInvocation{ReportFormat: "text"}
	defer inv.trackWarnings()()
	for range 2 {
		inv.startReport()
		if reportOutput().Writer != inv.stdout || log.StandardLogger().Out != inv.stdout || inv.stdout.out != os.Stdout {
			t.Error("check findings must use stdout")
		}
		if outputFor(CheckError).Writer != os.Stderr || executionLog().Out != &original {
			t.Error("execution failures must retain the diagnostic stream")
		}
		inv.stopReport()
		if reportOutput().Writer != os.Stderr || log.StandardLogger().Out != &original || executionLog() != log.StandardLogger() {
			t.Fatal("output leaked after check-commits")
		}
	}
}

// Simulate a destination that accepts every write except the result line.
type shortResultWriter struct{}

func (shortResultWriter) Write(b []byte) (int, error) {
	if bytes.Contains(b, []byte("Result:")) {
		return len(b) - 1, nil
	}
	return len(b), nil
}

func TestReportFinalWriteFailure(t *testing.T) {
	defer log.SetOutput(log.StandardLogger().Out)
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	var diagnostics bytes.Buffer
	log.SetOutput(&diagnostics)
	p := &MarkdownPreview{Path: filepath.Join(t.TempDir(), "preview.md"), Limit: MinPreviewLimit}
	inv := &CheckInvocation{ReportFormat: "text", MarkdownPreview: p, SummaryShown: true}
	defer inv.trackWarnings()()
	inv.startReport()
	defer inv.stopReport()
	inv.stdout.out = shortResultWriter{}

	// PASSED fits exactly. INCOMPLETE must trigger whole-section truncation.
	const heading = "### 2. Summary\n\n"
	padding := MinPreviewLimit - utf8.RuneCountInString("\n"+heading+inv.resultLine(CheckPassed)+"\n")
	p.reset()
	io.WriteString(p, strings.Repeat("译", padding))
	p.setSummary(2, "")
	if got := inv.finishReport(CheckPassed); got != CheckError {
		t.Fatalf("result = %v, want CheckError", got)
	}
	if !strings.Contains(diagnostics.String(), "cannot write report to stdout: short write") {
		t.Fatal(diagnostics.String())
	}
	got, err := os.ReadFile(p.Path)
	if err != nil {
		t.Fatal(err)
	}
	if want := previewNotice + heading + "❌ Result: INCOMPLETE\n"; string(got) != want {
		t.Fatalf("preview = %q, want %q", got, want)
	}
}
