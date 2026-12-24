package util

import (
	"errors"
	"maps"
	"os"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func assertPoFiles(t *testing.T, inv *CheckInvocation, want ...poFileResult) {
	t.Helper()
	if inv.poReport == nil || len(inv.poReport.files) != len(want) {
		t.Fatalf("report %+v, want files %+v", inv.poReport, want)
	}
	for i, file := range inv.poReport.files {
		if file.path != want[i].path || file.pot != want[i].pot || file.result != want[i].result {
			t.Errorf("file %d: %+v, want %+v", i, file, want[i])
		}
	}
}

func TestPoReportPatternCounts(t *testing.T) {
	t.Chdir(t.TempDir())
	for key, value := range map[string]any{"pot-file": "no", "check--no-check-filter": true} {
		defer viper.Set(key, viper.Get(key))
		viper.Set(key, value)
	}
	defer viper.Set("check--report-typos", viper.Get("check--report-typos"))
	writeReviewCheckFile(t, "fr.po", gitCatalogFixture("fr.po", `msgid "missing $command and $res"
msgstr "absent"

msgid "missing $foo"
msgstr "inconnu"
`))
	inv := new(CheckInvocation)
	for _, tc := range []struct {
		mode   string
		level  log.Level
		status CheckResult
		want   int
	}{
		{"error", log.ErrorLevel, CheckFailed, 2},
		{"warn", log.WarnLevel, CheckPassed, 2},
		{"none", log.InfoLevel, CheckPassed, 0},
	} {
		viper.Set("check--report-typos", tc.mode)
		output := adviceOutput(t, func() {
			if status := inv.CheckPo("auto", "no", "fr.po"); status != tc.status {
				t.Errorf("%s: status %v", tc.mode, status)
			}
		})
		file := inv.poReport.files[0]
		patterns := 0
		for key, n := range file.issues {
			if key.category == "pattern" {
				patterns += n
			}
		}
		if file.syntaxPassed != 1 || patterns != tc.want || file.issues[poIssue{"pattern", "keep-word", tc.level}] != tc.want {
			t.Errorf("%s: %+v\n%s", tc.mode, file, output)
		}
	}
}

func TestPoReportPrimaryCounts(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	defer viper.Set("check--report-file-locations", viper.Get("check--report-file-locations"))
	viper.Set("check--report-file-locations", "none")
	log.SetLevel(log.ErrorLevel)
	file := &poFileResult{path: "fr.po"}
	inv := &CheckInvocation{poReport: &poReport{current: file}}
	defer inv.trackWarnings()()
	adviceOutput(t, func() {
		var merged FormatFindings
		key := FormatFindingKey{Rule: "format.newline", Reason: "end", Actual: "msgstr without newline"}
		for _, source := range []string{"native", "Go"} {
			merged.Add(FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel, Sources: []string{source}})
		}
		merged.report("[fr.po]")
		// Count the warning even though visibility hides it.
		poAssessment{native: msgfmtResult{input: file.path, lines: []msgfmtLine{
			{msgfmtDiagnostic, "fr.po:3: warning: review this"},
			{msgfmtDiagnostic, "  continued"},
			{msgfmtStatistics, "1 translated message."},
		}}}.report("[fr.po]")
		poAssessment{native: msgfmtResult{input: file.path, status: CheckFailed, err: errors.New("exit status 1"), lines: []msgfmtLine{
			{msgfmtDiagnostic, "fr.po:5: broken"},
			{msgfmtDiagnostic, "  continued"},
			{msgfmtSummary, "msgfmt: found 1 fatal error"},
		}}}.report("[fr.po]")
		issues := []diagnostic{{Message: "location", Details: []diagnosticDetail{{"Fix", []string{"one", "two"}}}}}
		if reportPoFilter(&FileRevision{File: file.path}, "[fr.po]", issues, CheckFailed) != CheckPassed {
			t.Error("downgraded filter failed")
		}
		for range 2 {
			reportDiagnostics("filter", log.InfoLevel, reportAlways, "[fr.po]", issues)
		}
	})
	want := map[poIssue]int{
		{"format", "format.newline", log.ErrorLevel}: 1,
		{"syntax", "msgfmt", log.WarnLevel}:          1,
		{"syntax", "msgfmt", log.ErrorLevel}:         1,
		{"filter", "locations", log.InfoLevel}:       1,
	}
	if file.syntaxPassed != 1 || !maps.Equal(file.issues, want) {
		t.Errorf("got %+v, want 1 syntax success and %v", file, want)
	}
}

func TestPoReportPluralCounts(t *testing.T) {
	file := &poFileResult{path: "fr.po"}
	inv := &CheckInvocation{poReport: &poReport{current: file}}
	defer inv.trackWarnings()()
	lines := []msgfmtLine{
		{msgfmtDiagnostic, "<stdin>:2: nplurals = 3..."},
		{msgfmtDiagnostic, "<stdin>:7: ...but some messages have only 2 plural forms"},
		{msgfmtDiagnostic, "<stdin>:9: broken"},
		{msgfmtDiagnostic, "<stdin>:2: nplurals = 1..."},
		{msgfmtDiagnostic, "<stdin>:12: ...but some messages have 2 plural forms"},
	}
	output := adviceOutput(t, func() {
		poAssessment{native: msgfmtResult{input: "<stdin>", status: CheckFailed, lines: lines}}.report("[fr.po]")
	})
	if got := file.issues[poIssue{"syntax", "msgfmt", log.ErrorLevel}]; got != 3 {
		t.Errorf("got %d errors, want 2 plural mismatches and 1 independent error", got)
	}
	for _, line := range lines {
		if !strings.Contains(output, line.text) {
			t.Errorf("missing %q in %s", line.text, output)
		}
	}
}

func TestCheckPoReportFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	for key, value := range map[string]any{"pot-file": "no", "check--no-check-filter": true} {
		defer viper.Set(key, viper.Get(key))
		viper.Set(key, value)
	}
	if err := os.Mkdir("po", 0700); err != nil {
		t.Fatal(err)
	}
	const clean = "msgid \"hello\"\nmsgstr \"bonjour\"\n"
	const marked = "msgid \"hello\"\nmsgstr \"\u202eBonjour\u202c\"\n\nmsgid \"hi\"\nmsgstr \"\u202eSalut\u202c\"\n"
	writeReviewCheckFile(t, "fr.po", gitCatalogFixture("fr.po", clean))
	writeReviewCheckFile(t, "po/fr.po", gitCatalogFixture("fr.po", marked))
	writeReviewCheckFile(t, "git.pot", potCheckPOHeader("msgid \"hello\"\nmsgstr \"\"\n"))
	inv := new(CheckInvocation)
	var result CheckResult
	output := adviceOutput(t, func() {
		result = inv.CheckPo("auto", "no", "po/fr.po", "po", "fr.po", "fr.po")
	})
	if result != CheckFailed || strings.Count(output, "directional override") != 2 {
		t.Fatalf("deferred Unicode result %v: %s", result, output)
	}
	assertPoFiles(t, inv, poFileResult{path: "po/fr.po", result: CheckFailed}, poFileResult{path: "fr.po"})
	unicode := poIssue{"unicode", invisibleRule, log.ErrorLevel}
	if inv.poReport.files[0].issues[unicode] != 2 || inv.poReport.files[1].issues[unicode] != 0 {
		t.Fatalf("deferred findings: %+v", inv.poReport.files)
	}

	// With a fixed template, the PO uses a trusted session. An independent
	// POT still runs its own checks and lacks Documentation/config here.
	if got := inv.CheckPo("auto", "git.pot", "git.pot", "fr.po"); got != CheckError {
		t.Fatalf("standalone POT result %v", got)
	}
	assertPoFiles(t, inv, poFileResult{path: "fr.po"}, poFileResult{path: "git.pot", pot: true, result: CheckError})
	if got := inv.CheckPo("auto", "git.pot", "fr.po"); got != CheckPassed {
		t.Fatalf("fixed template result %v", got)
	}
	assertPoFiles(t, inv, poFileResult{path: "fr.po"})
	if got := inv.CheckPo("auto", "no"); got != CheckError || inv.poReport != nil {
		t.Fatalf("empty call returned %v, report %+v", got, inv.poReport)
	}
}
