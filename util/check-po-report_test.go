package util

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func TestPoReportStatistics(t *testing.T) {
	po, err := ParsePoEntries([]byte(`msgid ""
msgstr "Project-Id-Version: Git\n"

msgid "same"
msgstr "same"

msgid "one"
msgid_plural "many"
msgstr[0] ""
msgstr[1] "plusieurs"

#, fuzzy
msgid "uncertain"
msgstr ""

msgid "missing"
msgstr ""

#~ msgid "obsolete"
#~ msgstr "old"
`))
	if err != nil {
		t.Fatal(err)
	}
	stats := poEntryStats(po.Entries)
	r := poReport{files: []poFileResult{{path: "po/fr.po", stats: stats}, {path: "git.pot", pot: true}}}
	rows := func() string {
		return strings.Join(strings.Fields(r.statistics(plainText)), " ")
	}
	const single = "File Translated Fuzzy Untranslated po/fr.po 2 1 1"
	if got := rows(); got != single {
		t.Fatal(got)
	}
	r.files = append(r.files, poFileResult{path: "de.po", stats: stats})
	if got := rows(); got != single+" de.po 2 1 1 Total 4 2 2" {
		t.Fatal(got)
	}
	r.files[0].stats = nil
	if got := rows(); !strings.HasSuffix(got, "po/fr.po ? ? ? de.po 2 1 1 Total ? ? ?") {
		t.Fatal(got)
	}
	r.files[0].comparison = &poComparison{1, 2}
	if got := rows(); !strings.HasSuffix(got, "po/fr.po ? ? ? 1 2 de.po 2 1 1 - - Total ? ? ? 1 2") {
		t.Fatal(got)
	}
	r.files[2].comparison = &poComparison{unknownStat, unknownStat}
	if got := rows(); !strings.HasSuffix(got, "Total ? ? ? ? ?") {
		t.Fatal(got)
	}
	template := &GettextPO{Entries: append(slices.Clone(po.Entries), GettextEntry{MsgID: "added"})}
	r.files[0].core = &coreCoverage{missing: unknownStat}
	r.files[0].core.measure(template, nil)
	r.files[2].core = &coreCoverage{}
	r.files[2].core.measure(template, po)
	if got := rows(); !strings.HasSuffix(got, "po/fr.po 5 ? ? ? ? de.po 5 2 1 1 1 Total 10 ? ? ? ?") {
		t.Fatal(got)
	}
	duplicate := &GettextPO{Entries: append(po.Entries, po.Entries[0])}
	r.files[0].core.measure(template, duplicate)
	if got := rows(); !strings.HasSuffix(got, "po/fr.po 5 ? ? ? 1 de.po 5 2 1 1 1 Total 10 ? ? ? 2") {
		t.Fatal(got)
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

func configureDirectReport(t *testing.T) {
	t.Helper()
	for key, value := range map[string]any{"pot-file": "no", "check--no-check-filter": true, "check--report-typos": "error"} {
		old := viper.Get(key)
		t.Cleanup(func() { viper.Set(key, old) })
		viper.Set(key, value)
	}
	old := log.GetLevel()
	t.Cleanup(func() { log.SetLevel(old) })
	log.SetLevel(log.InfoLevel)
}

func TestPoReportMarkdownDiagnostics(t *testing.T) {
	t.Chdir(t.TempDir())
	configureDirectReport(t)
	writeReviewCheckFile(t, "fr.po", gitCatalogFixture("fr.po", `msgid "missing $command\nsecond line"
msgstr "absent\ndeuxième ligne"
`))
	writeReviewCheckFile(t, "de.po", gitCatalogFixture("de.po", "msgid \"same\"\nmsgstr \"same\"\n"))
	inv := &CheckInvocation{ReportFormat: "markdown"}
	output := reportStdout(t, func() {
		if status := inv.CheckPo("auto", "no", "fr.po", "de.po"); status != CheckFailed {
			t.Errorf("unexpected status %v", status)
		}
	})
	for _, want := range []string{"### 1. File checks\n\n`fr.po`", "**ERROR — msgid/msgstr pattern check**",
		"- **ERROR** `[fr.po:8]`", "```text\nSource:\nmissing $command\nsecond line\nTranslation:\nabsent\ndeuxième ligne\n```", "**Fix:**"} {
		if !strings.Contains(output, want) {
			t.Errorf("missing %q in %s", want, output)
		}
	}
	if strings.Contains(output, "\x1b") {
		t.Fatalf("expected colorless stdout: %q", output)
	}
}

func TestPoReportMarkdownLiterals(t *testing.T) {
	t.Chdir(t.TempDir())
	configureDirectReport(t)
	const dir = "a|`<details>\n::error::\x1b[31m##[warning]"
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	const path = dir + "/fr.po"
	// Exceed the historical preview limit while keeping each PO line short.
	long := strings.Repeat("abcdefghij", 100)
	body := "msgid \"missing $command\"\nmsgstr \"\"\n" +
		"\"a|b\\n````\\n<summary>\\n ::error::fake\\n##[warning]fake\\n\"\n" +
		strings.Repeat("\""+long+"\\n\"\n", 65) + "\"last line\"\n"
	writeReviewCheckFile(t, path, gitCatalogFixture(path, body))
	inv := &CheckInvocation{ReportFormat: "markdown"}
	out := reportStdout(t, func() {
		if got := inv.CheckPo("auto", "no", path); got != CheckFailed {
			t.Errorf("unexpected status %v", got)
		}
	})
	const label = "a|`\\x3cdetails>\\n::error::\\x1b[31m##\\x5bwarning]/fr.po"
	for _, want := range []string{
		"``[" + label + ":8]``",
		"| ``" + strings.ReplaceAll(label, "|", "\\|") + "`` ",
		"\n`````text\nSource:\nmissing $command\nTranslation:\na|b\n````\n\\x3csummary>\n \\x3a:error::fake\n##\\x5bwarning]fake\n" +
			strings.Repeat(long+"\n", 65) + "last line\n`````\n",
		"- ``" + label + "``: 1 pattern issue",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want[:min(150, len(want))], out[:min(1000, len(out))])
		}
	}
	for _, unsafe := range []string{"\x1b", "<details>", "<summary>", "##[", "\n::", "\n ::", previewNotice} {
		if strings.Contains(out, unsafe) {
			t.Errorf("unexpected %q in Markdown", unsafe)
		}
	}
	if strings.Count(out, "\n### ") != 2 || !strings.HasSuffix(out, "❌ Result: FAILED\n") {
		t.Error("missing statistics, summary or final result")
	}
}

func TestPoReportBetweenCommitChecks(t *testing.T) {
	t.Setenv("GITHUB_EVENT_NAME", "")
	preparePoFilterTestRepo(t, gitCatalogFixture("test.po", "msgid \"a\"\nmsgstr \"b\"\n"))
	configureDirectReport(t)
	writeReviewCheckFile(t, "fr.po", gitCatalogFixture("fr.po", "msgid \"a\"\nmsgstr \"b\"\n"))
	writeReviewCheckFile(t, "de.po", `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Language: de\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"
"PO-Revision-Date: 2021-03-04 22:41+0800\n"
"Last-Translator: A U Thor <author@example.com>\n"
"Language-Team: none\n"
"MIME-Version: 1.0\n"

msgid "a"
msgstr "b"
`)
	logger := log.StandardLogger()
	defer log.SetOutput(logger.Out)
	history := &CheckInvocation{ReportFormat: "text", MarkdownPreview: &MarkdownPreview{Limit: MinPreviewLimit}}
	direct := &CheckInvocation{ReportFormat: "markdown"}
	run := func(want CheckResult, runCheck func() CheckResult) string {
		t.Helper()
		out, err := os.Create("stdout")
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		defer func(old *os.File) { os.Stdout = old }(os.Stdout)
		os.Stdout = out
		diagnostics := adviceOutput(t, func() {
			log.SetOutput(os.Stderr)
			format, reset := logger.Formatter, colorReset
			if got := runCheck(); got != want {
				t.Errorf("got %v, want %v", got, want)
			}
			if logger.Out != os.Stderr || logger.Formatter != format || colorReset != reset || activePreview() != nil || reportingCheck.Load() != nil {
				t.Fatal("report state leaked")
			}
		})
		main, err := os.ReadFile("stdout")
		if err != nil {
			t.Fatal(err)
		}
		report := string(main)
		if want == CheckError {
			if !strings.Contains(diagnostics, "missing.pot") || strings.Contains(diagnostics, "Result:") {
				t.Fatalf("expected template error on stderr: %q", diagnostics)
			}
		} else if diagnostics != "" {
			t.Fatalf("unexpected stderr: %q", diagnostics)
		}
		if strings.Contains(report, "\x1b") || strings.Count(report, "Result:") != 1 {
			t.Fatalf("unexpected streams: %q, %q", main, diagnostics)
		}
		return report
	}
	checkRange := func() CheckResult { return history.CheckCommits([]string{"HEAD"}, nil, "no") }
	first := run(CheckFailed, checkRange)
	preview := history.MarkdownPreview.String()
	if strings.Contains(first, "**ERROR —") || !strings.Contains(preview, previewNotice) || !strings.HasSuffix(preview, "❌ Result: FAILED\n") {
		t.Fatalf("initial report %q preview %q", first, preview)
	}
	md := run(CheckPassed, func() CheckResult { return direct.CheckPo("auto", "no", "fr.po") })
	if !strings.Contains(md, "### Translation statistics") || !direct.hasWarnings.Load() {
		t.Fatal(md)
	}
	failed := run(CheckError, func() CheckResult { return direct.CheckPo("auto", "missing.pot", "de.po") })
	if !strings.Contains(failed, "missing.pot") || !strings.HasSuffix(failed, "❌ Result: INCOMPLETE\n") {
		t.Fatal(failed)
	}
	direct.ReportFormat = "text"
	plain := run(CheckPassed, func() CheckResult { return direct.CheckPo("auto", "no", "de.po") })
	if strings.Contains(plain, "### ") || strings.Contains(plain, "fr.po") || direct.hasWarnings.Load() ||
		!strings.HasSuffix(plain, "✅ Result: PASSED\n") || history.MarkdownPreview.String() != preview {
		t.Fatal(plain)
	}
	history.ReportFormat = "markdown"
	last := run(CheckFailed, checkRange)
	if !strings.Contains(last, "**ERROR —") || history.MarkdownPreview.String() != preview {
		t.Fatalf("final report %q preview %q", last, history.MarkdownPreview.String())
	}
}

func TestPoReportMarkdownTerminal(t *testing.T) {
	output := adviceOutput(t, func() {
		inv := &CheckInvocation{ReportFormat: "markdown"}
		defer inv.beginCheck()()
		inv.poReport = &poReport{format: markdown}
		setReportColors(true)
		out := reportOutput()
		out.mdBanner(log.ErrorLevel, "Syntax")
		out.writeReportLine(log.WarnLevel, "[fr.po:23] (core)", "warning", reportNested)
		out.writeReportLine(log.ErrorLevel, "[fr.po] (core)", "error", reportNested)
		out.writeDetails(log.ErrorLevel, "", []diagnosticDetail{{"Expected", []string{"foo"}}, {"Found", []string{"bar"}}})
	})
	for _, want := range []string{"**WARNING** `[fr.po:23]` (core)", "**ERROR** `[fr.po]` (core)", "**Expected:** foo", "**Found:** bar"} {
		if !strings.Contains(output, want) || strings.Contains(output, "\x1b") {
			t.Fatalf("expected colorless %q in %q", want, output)
		}
	}
}

func TestPoReportSummaryOrder(t *testing.T) {
	r := poReport{files: []poFileResult{
		{path: "fr.po", order: 1, result: CheckError, syntaxPassed: 1, executionErrors: []string{"index"}},
		{path: "de.po", order: 2, syntaxPassed: 1},
		{path: "git.pot", pot: true, result: CheckFailed},
	}}
	r.files[0].count("pattern", "keep-word", log.ErrorLevel, 3)
	r.files[1].count("pattern", "keep-word", log.WarnLevel, 2)
	r.files[1].count("filter", "locations", log.InfoLevel, 1)
	r.files[2].count("header", "header.project", log.ErrorLevel, 1)
	s := r.summarize(plainText)
	if s.files.String() != "1 passed, 1 failed, 1 incomplete" || s.execution != 1 ||
		s.totals.String() != "4 errors, 2 warnings" || len(s.byCategory) != 2 ||
		s.byCategory["pattern"].String() != "3 errors, 2 warnings" ||
		!slices.Equal(s.failures, []string{"git.pot: 1 header issue", "fr.po: 3 pattern issues, 1 execution error (index)"}) {
		t.Fatal(s.body(plainText))
	}
}

func TestPoReportExecutionErrors(t *testing.T) {
	repoPo := preparePoFilterTestRepo(t, gitCatalogFixture("fr.po", ""))
	for key, value := range map[string]any{"pot-file": "no", "check--no-check-filter": false, "check--report-typos": "error", "config": ""} {
		defer viper.Set(key, viper.Get(key))
		viper.Set(key, value)
	}
	file := filepath.Join(filepath.Dir(repoPo), "fr.po")
	const clean = "msgid \"missing $command\"\nmsgstr \"absent $command\"\n"
	writeReviewCheckFile(t, file, gitCatalogFixture(file, strings.Replace(clean, "absent $command", "absent", 1)))
	inv := new(CheckInvocation)
	check := func(want CheckResult, reasons ...string) {
		t.Helper()
		if got := inv.CheckPo("auto", "no", file); got != want {
			t.Fatalf("status %v, want %v", got, want)
		}
		assertPoFiles(t, inv, poFileResult{path: file, result: want})
		f := inv.poReport.files[0]
		if len(inv.poReport.callErrors) != 0 || !slices.Equal(f.executionErrors, reasons) ||
			(f.issues[poIssue{"pattern", "keep-word", log.ErrorLevel}] == 1) != (want != CheckPassed) {
			t.Fatalf("unexpected errors after retry: %+v", inv.poReport)
		}
	}
	check(CheckError, "index")
	cmd := exec.Command("git", "add", file)
	cmd.Env = gitTestEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}
	check(CheckFailed)
	writeReviewCheckFile(t, file, gitCatalogFixture(file, clean))
	check(CheckPassed)

	// An out-of-tree PO fails before the filter can inspect the index.
	file = filepath.Join(t.TempDir(), "fr.po")
	writeReviewCheckFile(t, file, gitCatalogFixture(file, strings.Replace(clean, "absent $command", "absent", 1)))
	check(CheckError, "repository")
}

func TestPoReportSharedErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	defer viper.Set("check--no-check-filter", viper.Get("check--no-check-filter"))
	defer viper.Set("config", viper.Get("config"))
	viper.Set("check--no-check-filter", true)
	const body = "msgid \"hello\"\nmsgstr \"hi\"\n"
	for _, file := range []string{"fr.po", "de.po"} {
		writeReviewCheckFile(t, file, gitCatalogFixture(file, body))
	}
	inv := new(CheckInvocation)
	for _, policy := range []string{"auto", "git-l10n"} {
		viper.Set("config", "absent.yaml")
		if inv.CheckPo(policy, "git.pot", "fr.po", "de.po") != CheckError {
			t.Fatal("invalid shared configuration passed")
		}
		assertPoFiles(t, inv)
		if !slices.Equal(inv.poReport.callErrors, []poCallError{{"git.pot", "template setup"}}) {
			t.Fatalf("setup errors: %+v", inv.poReport)
		}
		viper.Set("config", "")
		if inv.CheckPo(policy, "git.pot", "fr.po", "missing.po", "de.po") != CheckError {
			t.Fatal("missing input and template passed")
		}
		assertPoFiles(t, inv, poFileResult{path: "fr.po", result: CheckError}, poFileResult{path: "de.po", result: CheckError})
		if !slices.Equal(inv.poReport.callErrors, []poCallError{{"missing.po", "input"}, {"git.pot", "template"}}) {
			t.Fatalf("call errors: %+v", inv.poReport)
		}
		for _, f := range inv.poReport.files {
			if !f.templateBlocked || len(f.executionErrors) != 0 || f.syntaxPassed != 1 {
				t.Fatalf("shared failure: %+v", f)
			}
		}
	}
	writeReviewCheckFile(t, "git.pot", potCheckPOHeader("msgid \"hello\"\nmsgstr \"\"\n"))
	if inv.CheckPo("auto", "git.pot", "missing.po", "fr.po") != CheckError {
		t.Fatal("missing input passed")
	}
	assertPoFiles(t, inv, poFileResult{path: "fr.po"})
	if inv.poReport.files[0].templateBlocked || !slices.Equal(inv.poReport.callErrors, []poCallError{{"missing.po", "input"}}) {
		t.Fatalf("retry: %+v", inv.poReport)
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
	if strings.Contains(output, "<stdin>") {
		t.Errorf("stdin label in catalog report: %s", output)
	}
	for _, line := range lines {
		number, body, _ := strings.Cut(strings.TrimPrefix(line.text, "<stdin>:"), ": ")
		want := "[fr.po:" + number + "] " + body
		if !strings.Contains(strings.Join(strings.Fields(output), " "), want) {
			t.Errorf("missing %q in %s", want, output)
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
