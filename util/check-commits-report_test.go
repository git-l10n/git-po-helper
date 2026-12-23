package util

import (
	"bytes"
	"strings"
	"testing"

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

func TestReviewScope(t *testing.T) {
	v := pathReview{final: true, commits: map[string]bool{}}
	if got := v.scope(); got != "final changes only" {
		t.Fatal(got)
	}
	v.commits["a"] = true
	v.final = false
	if got := v.scope(); got != "1 commit, history only" {
		t.Fatal(got)
	}
	v.commits["b"] = true
	v.final = true
	if got := v.scope(); got != "2 commits, present in final changes" {
		t.Fatal(got)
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
	for _, label := range []string{"Lost (error)", "New-fuzzy (warning)", "Now-source (warning)"} {
		if strings.Count(out.String(), label) != 1 {
			t.Errorf("expected one explanation for %s in %s", label, out.String())
		}
	}
	for _, want := range []string{"1 commit, present in final changes", "fr (head): fuzzy=6", "es: comparison unavailable", "❌ Result: INCOMPLETE", "6 lost, 6 new-fuzzy, 6 now-source"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	flat := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"de 0 ? 0 - - - -", "it 0 new 0 - - - -"} {
		if !strings.Contains(flat, want) {
			t.Errorf("missing %q in %s", want, flat)
		}
	}
	if strings.Count(diagnostics, "translation.lost (base)") != 6 || strings.Count(diagnostics, "translation.new-fuzzy (base)") != 5 || strings.Count(diagnostics, "translation.now-source (base)") != 5 || strings.Count(diagnostics, "use -v") != 2 || strings.Index(diagnostics, "translation.new-fuzzy") < strings.LastIndex(diagnostics, "translation.lost") {
		t.Fatalf("unexpected diagnostics:\n%s", diagnostics)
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
