package util

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
)

func TestReviewPOTBackfillPreservesResultMetadataAndTime(t *testing.T) {
	target, paths := lifecycleFixture(t)
	if output, err := exec.Command("git", "init", paths.BaseDir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	if err := PrepareReviewInputWithContext(target, paths.InputPO); err != nil {
		t.Fatal(err)
	}
	input, err := os.ReadFile(paths.InputPO)
	if err != nil {
		t.Fatal(err)
	}
	potDir := filepath.Join(paths.BaseDir, PoDir)
	if err := os.Mkdir(potDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, filepath.Join(potDir, GitPot), "msgid \"Unrelated\"\nmsgstr \"\"\n")
	result := map[string]interface{}{
		"total_entries": 1,
		"issues":        []ReviewIssue{},
		"extra":         "preserve",
		"precheck":      &ReviewPrecheck{InputDigest: reviewDigest(input), ReviewChecks: ReviewChecks{POTStatus: reviewPOTMissing}},
	}
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := saveReviewJSONDocument(result, paths.ResultJSON, past); err != nil {
		t.Fatal(err)
	}
	agentLock, err := lockPromptReview(paths.BaseDir, false)
	if err != nil {
		t.Fatal(err)
	}
	duringAgent, err := GetReviewReportWithPOTBackfill(paths.BaseDir)
	agentLock.Close()
	if err != nil || duringAgent.Precheck == nil || duringAgent.Precheck.POTStatus != reviewPOTMissing {
		t.Fatalf("report updated precheck while agent was active: %+v, %v", duringAgent, err)
	}

	lock, err := lockReviewResults(paths.BaseDir)
	if err != nil {
		t.Fatal(err)
	}
	reportReady := make(chan struct{})
	go func() {
		defer close(reportReady)
		duringWrite, err := GetReviewReportWithPOTBackfill(paths.BaseDir)
		if err != nil || duringWrite.Precheck == nil || duringWrite.Precheck.POTStatus != reviewPOTChecked {
			t.Errorf("unexpected concurrent report: %+v, %v", duringWrite, err)
		}
	}()
	select {
	case <-reportReady:
		lock.Close()
		t.Fatal("report bypassed the review result lock")
	case <-time.After(30 * time.Millisecond):
	}
	result["extra"] = "replacement"
	err = saveReviewJSONDocument(result, paths.ResultJSON, past)
	lock.Close()
	<-reportReady
	if err != nil {
		t.Fatal(err)
	}
	report, err := GetReviewReportWithPOTBackfill(paths.BaseDir)
	if err != nil || report.Precheck == nil || report.Precheck.POTStatus != reviewPOTChecked || len(report.Precheck.Risks) != 1 {
		t.Fatalf("unexpected backfilled report: %+v, %v", report, err)
	}
	data, err := os.ReadFile(paths.ResultJSON)
	if err != nil || !bytes.Contains(data, []byte(`"extra": "replacement"`)) {
		t.Fatalf("backfill did not preserve result metadata: %s, %v", data, err)
	}
	info, err := os.Stat(paths.ResultJSON)
	if err != nil || !info.ModTime().Equal(past) {
		t.Fatalf("backfill changed result modification time: %v, %v", info, err)
	}
}

func TestAggregateReviewBatchesPreservesMatchingPrecheck(t *testing.T) {
	for _, tc := range []struct {
		name, suffix string
	}{
		{"matching input", ""},
		{"changed input bytes", "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			if err := PrepareReviewInputWithContext(target, paths.InputPO); err != nil {
				t.Fatal(err)
			}
			input, err := os.ReadFile(paths.InputPO)
			if err != nil {
				t.Fatal(err)
			}
			precheck := &ReviewPrecheck{InputDigest: reviewDigest(input), ReviewChecks: ReviewChecks{Warning: "persisted warning"}}
			if err := saveReviewJSON(&ReviewResult{Precheck: precheck}, paths.ResultJSON); err != nil {
				t.Fatal(err)
			}
			writeLifecycleFile(t, paths.InputPO, string(input)+tc.suffix)
			writeLifecycleFile(t, paths.ReviewResultJSONPath(1), `{"total_entries":1,"issues":[]}`)
			past := time.Now().Add(-time.Hour)
			if err := os.Chtimes(paths.ResultJSON, past, past); err != nil {
				t.Fatal(err)
			}
			report, err := GetReviewReport(paths.BaseDir)
			if err != nil || report.Context == nil {
				t.Fatalf("report = %+v, %v", report, err)
			}
			if (report.Precheck != nil) != (tc.suffix == "") {
				t.Fatalf("unexpected report precheck: %+v", report.Precheck)
			}
			saved, err := loadReviewJSONFromFile(paths.ResultJSON)
			if err != nil || (saved.Precheck != nil) != (tc.suffix == "") {
				t.Fatalf("unexpected aggregated result: %+v, %v", saved, err)
			}
		})
	}
}

func TestGetReviewReportContext(t *testing.T) {
	for _, name := range []string{"bound", "ordinary PO", "ordinary JSON", "digest mismatch"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			plain := strings.HasPrefix(name, "ordinary")
			if plain {
				format := strings.TrimPrefix(name, "ordinary ")
				path := filepath.Join(paths.BaseDir, "review-input."+strings.ToLower(format))
				if err := PrepareReviewData("", target.OldFile, "", target.NewFile, path, false, format == "JSON", false); err != nil {
					t.Fatal(err)
				}
			} else if err := PrepareReviewInputWithContext(target, paths.InputPO); err != nil {
				t.Fatal(err)
			}
			if name == "digest mismatch" {
				tamperReviewCatalog(t, paths.InputPO)
			}
			writeLifecycleFile(t, paths.ResultJSON, `{"total_entries":1,"issues":[]}`)
			logger := log.StandardLogger()
			hooks := logger.ReplaceHooks(make(log.LevelHooks))
			t.Cleanup(func() { logger.ReplaceHooks(hooks) })
			hook := logtest.NewLocal(logger)
			result, err := GetReviewReport(paths.BaseDir)
			if err != nil {
				t.Fatal(err)
			}
			warned := false
			for _, entry := range hook.AllEntries() {
				if entry.Level == log.WarnLevel && strings.Contains(entry.Message, paths.InputPO) {
					warned = true
				}
			}
			if (result.Context != nil) != (name == "bound") || warned != (name == "digest mismatch") {
				t.Fatalf("unexpected context or warning: context = %+v, warned = %t", result.Context, warned)
			}
			output := captureReviewContextReport(t, result)
			field := "Review context: unavailable"
			if name == "bound" {
				field = "Old file:"
			}
			if !strings.Contains(output, field) || !strings.Contains(output, "Review score: 100/100") {
				t.Fatalf("unexpected report: %s", output)
			}
		})
	}
}

func captureReviewContextReport(t *testing.T, result *ReviewResult) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	stdout := os.Stdout
	defer func() { os.Stdout = stdout }()
	os.Stdout = writer
	PrintReviewReportResult(result)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if _, err := output.ReadFrom(reader); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func TestReviewReportChecks(t *testing.T) {
	context := `menu\"path`
	checks := &ReviewChecks{
		Warning: "missing po/git.pot",
		Risks: []ReviewRisk{{
			Reason: ReviewRiskObsolete, MsgID: `line 1\nline 2`, MsgCtxt: &context,
			MsgIDPlural: `lines\n`, MsgStr: []string{"", `translated\t\"lines\"`},
		}},
	}
	for _, name := range []string{"saved", "ordinary", "legacy inline ignored"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			if name == "ordinary" {
				if err := PrepareReviewData("", target.OldFile, "", target.NewFile, paths.InputPO, false, true, false); err != nil {
					t.Fatal(err)
				}
			} else if err := PrepareReviewInputWithContext(target, paths.InputPO); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(paths.InputPO)
			if err != nil {
				t.Fatal(err)
			}
			result := &ReviewResult{Issues: []ReviewIssue{{MsgID: "File", Score: 1, SuggestMsgstr: []string{"Reviewed"}}}}
			if name == "saved" {
				result.Precheck = &ReviewPrecheck{InputDigest: reviewDigest(before), ReviewChecks: *checks}
			} else if name == "legacy inline ignored" {
				before = bytes.Replace(before, []byte(`"input_digest":`),
					[]byte(`"checks":{"warning":"obsolete inline warning","risks":[{"reason":"obsolete","msgid":"Old finding"}]},"input_digest":`), 1)
				writeLifecycleFile(t, paths.InputPO, string(before))
			}
			if err := saveReviewJSON(result, paths.ResultJSON); err != nil {
				t.Fatal(err)
			}
			report, err := GetReviewReport(paths.BaseDir)
			if err != nil {
				t.Fatal(err)
			}
			output := captureReviewContextReport(t, report)
			want := []string{"Review score: 33/100", "Total entries: 1"}
			if name == "saved" {
				want = append(want, "missing po/git.pot", "Issues (Obsolete entries)",
					`msgctxt: "menu\"path"`, `msgid: "line 1\nline 2"`,
					`msgid_plural: "lines\n"`, `msgstr[0]: ""`,
					`msgstr[1]: "translated\t\"lines\""`)
			} else {
				want = append(want, "no saved check results")
				if strings.Contains(output, "obsolete inline warning") || strings.Contains(output, "Old finding") {
					t.Fatalf("report used removed inline checks: %s", output)
				}
			}
			if name == "legacy inline ignored" && report.Context == nil {
				t.Fatal("report discarded provenance with the removed checks field")
			}
			for _, item := range want {
				if !strings.Contains(output, item) {
					t.Errorf("missing %q in %q", item, output)
				}
			}
			after, _ := os.ReadFile(paths.InputPO)
			applied, err := os.ReadFile(paths.OutputPO)
			if !bytes.Equal(before, after) || err != nil || !bytes.Contains(applied, []byte(`"Reviewed"`)) {
				t.Fatal("expected unchanged context and normal apply output")
			}
		})
	}
}

func TestCountReviewIssueScores(t *testing.T) {
	review := &ReviewResult{
		TotalEntries: 10,
		Issues: []ReviewIssue{
			{Score: 0}, {Score: 0},
			{Score: 1},
			{Score: 2}, {Score: 2}, {Score: 2},
		},
	}
	critical, major, minor := CountReviewIssueScores(review)
	if critical != 2 || major != 1 || minor != 3 {
		t.Errorf("CountReviewIssueScores: critical=%d major=%d minor=%d; want 2,1,3",
			critical, major, minor)
	}
	// Perfect is derived: TotalEntries - (2+1+3) = 4
	if got := review.TotalEntries - (critical + major + minor); got != 4 {
		t.Errorf("derived perfect = TotalEntries - (critical+minor+major) = %d; want 4", got)
	}
}

func TestIssueCount(t *testing.T) {
	t.Run("nil receiver", func(t *testing.T) {
		var r *ReviewResult
		if got := r.IssueCount(); got != 0 {
			t.Errorf("(*ReviewJSONResult)(nil).IssueCount() = %d; want 0", got)
		}
	})
	t.Run("empty issues", func(t *testing.T) {
		r := &ReviewResult{TotalEntries: 5, Issues: []ReviewIssue{}}
		if got := r.IssueCount(); got != 0 {
			t.Errorf("IssueCount() = %d; want 0", got)
		}
	})
	t.Run("only score 3 excluded", func(t *testing.T) {
		r := &ReviewResult{
			TotalEntries: 10,
			Issues: []ReviewIssue{
				{Score: 0}, {Score: 1}, {Score: 2}, {Score: 3}, {Score: 3},
			},
		}
		if got := r.IssueCount(); got != 3 {
			t.Errorf("IssueCount() = %d; want 3 (score 0,1,2 count; score 3 does not)", got)
		}
	})
	t.Run("all scores 0-2 count", func(t *testing.T) {
		r := &ReviewResult{
			TotalEntries: 4,
			Issues:       []ReviewIssue{{Score: 0}, {Score: 1}, {Score: 2}, {Score: 2}},
		}
		if got := r.IssueCount(); got != 4 {
			t.Errorf("IssueCount() = %d; want 4", got)
		}
	})
}

// minimalPoWithEntries returns a valid PO file content with n translatable entries
// (header plus n msgid/msgstr pairs). CountPoReportStats(.).Total() will be n.
func minimalPoWithEntries(n int) string {
	const header = `# Translation file
msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"

`
	var b string
	for i := 0; i < n; i++ {
		b += "msgid \"entry" + string(rune('a'+i%26)) + "\"\nmsgstr \"\"\n\n"
	}
	return header + b
}

func TestReportReviewWithTotalEntries(t *testing.T) {
	// Create a review JSON with 2 issues
	review := &ReviewResult{
		TotalEntries: 100,
		Issues: []ReviewIssue{
			{MsgID: "commit", Score: 0, Description: "term error", SuggestMsgstr: []string{"提交"}},
			{MsgID: "file", Score: 2, Description: "minor", SuggestMsgstr: []string{"档案"}},
		},
	}
	data, err := json.Marshal(review)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir %s: %v", tmpDir, err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll po: %v", err)
	}
	ps := GetReviewPathSet("po")
	if err := os.WriteFile(ps.ResultJSON, data, 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	// GetReviewReport requires the .po to exist; it sets TotalEntries from PO stats.
	if err := os.WriteFile(filepath.Join(ps.BaseDir, "review-input.po"), []byte(minimalPoWithEntries(2)), 0644); err != nil {
		t.Fatalf("write po failed: %v", err)
	}

	// Verify CalculateReviewScore works on the in-memory review
	score, err := CalculateReviewScore(review)
	if err != nil {
		t.Fatalf("CalculateReviewScore failed: %v", err)
	}
	if score < 95 || score > 100 {
		t.Errorf("expected score ~98, got %d", score)
	}

	result, err := GetReviewReport("po")
	if err != nil {
		t.Fatalf("GetReviewReport failed: %v", err)
	}
	// TotalEntries is taken from the PO file (2 entries), not from JSON
	totalEntries, err := result.GetTotalEntries()
	if err != nil {
		t.Fatalf("GetTotalEntries: %v", err)
	}
	if totalEntries != 2 {
		t.Errorf("expected TotalEntries 2 (from PO), got %d", totalEntries)
	}
	if len(result.Issues) != 2 {
		t.Errorf("expected 2 issues, got %d", len(result.Issues))
	}
	// PerfectCount is derived: 2 - (1 critical + 1 major) = 0
	if got := result.PerfectCount(); got != 0 {
		t.Errorf("PerfectCount() = %d, want 0", got)
	}
}

// TestApplyReviewJSONWithEscapes verifies that JSON escape sequences (\n, \t, etc.)
// are correctly converted to PO format so entries can be matched and suggestions applied.
func TestApplyReviewJSONWithEscapes(t *testing.T) {
	// PO format uses literal \n (backslash+n); JSON uses \n for newline.
	// After parsing, normalizeReviewIssuesToPoFormat converts JSON newline to PO \n.
	inputPO := `# Translation
msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"

msgid "line1\nline2"
msgstr "old"
`
	// JSON: "line1\nline2" decodes to line1+newline+line2; after normalize -> "line1\nline2" (PO format)
	reviewJSON := `{"total_entries": 1, "issues": [{"msgid": "line1\nline2", "score": 0, "description": "fix", "suggest_msgstr": "new1\nnew2"}]}`

	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir %s: %v", tmpDir, err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll po: %v", err)
	}
	ps := GetReviewPathSet("po")
	if err := os.WriteFile(ps.InputPO, []byte(inputPO), 0644); err != nil {
		t.Fatalf("write input PO: %v", err)
	}
	if err := os.WriteFile(ps.ResultJSON, []byte(reviewJSON), 0644); err != nil {
		t.Fatalf("write review JSON: %v", err)
	}

	review, err := loadReviewJSONFromFile(ps.ResultJSON)
	if err != nil {
		t.Fatalf("loadReviewJSONFromFile: %v", err)
	}
	if _, err := applyReviewJSON(review, ps.InputPO, ps.OutputPO); err != nil {
		t.Fatalf("applyReviewJSON: %v", err)
	}

	outData, err := os.ReadFile(ps.OutputPO)
	if err != nil {
		t.Fatalf("read output PO: %v", err)
	}
	outStr := string(outData)
	// PO format stores newline as literal \n (backslash+n); output should have the applied suggestion
	if !strings.Contains(outStr, "new1") || !strings.Contains(outStr, "new2") {
		t.Errorf("output PO should contain applied suggestion; got:\n%s", outStr)
	}
}

func TestDecodeReviewJSONBytes_MsgstrAndSuggestStringCompat(t *testing.T) {
	// LLM may emit msgstr / suggest_msgstr as strings; must normalize to []string.
	jsonStr := `{"total_entries": 2, "issues": [
		{"msgid": "a", "msgstr": "旧", "score": 1, "description": "d1", "suggest_msgstr": "新"},
		{"msgid": "b", "msgstr": ["x", "y"], "score": 2, "description": "d2", "suggest_msgstr": ["p", "q"]}
	]}`
	r, err := DecodeReviewJSONBytes([]byte(jsonStr))
	if err != nil {
		t.Fatalf("DecodeReviewJSONBytes: %v", err)
	}
	if len(r.Issues) != 2 {
		t.Fatalf("expected 2 issues, got %d", len(r.Issues))
	}
	if len(r.Issues[0].MsgStr) != 1 || r.Issues[0].MsgStr[0] != "旧" {
		t.Errorf("issue0 MsgStr: got %#v", r.Issues[0].MsgStr)
	}
	if len(r.Issues[0].SuggestMsgstr) != 1 || r.Issues[0].SuggestMsgstr[0] != "新" {
		t.Errorf("issue0 SuggestMsgstr: got %#v", r.Issues[0].SuggestMsgstr)
	}
	if len(r.Issues[1].MsgStr) != 2 || r.Issues[1].SuggestMsgstr[0] != "p" {
		t.Errorf("issue1 arrays: MsgStr=%#v SuggestMsgstr=%#v", r.Issues[1].MsgStr, r.Issues[1].SuggestMsgstr)
	}
	// ParseReviewJSON uses DecodeReviewJSONBytes then validates
	r2, err := ParseReviewJSON([]byte(`{"total_entries": 1, "issues": [{"msgid": "m", "msgstr": "s", "score": 0, "description": "ok", "suggest_msgstr": "t"}]}`))
	if err != nil {
		t.Fatalf("ParseReviewJSON string fields: %v", err)
	}
	if len(r2.Issues) != 1 || len(r2.Issues[0].SuggestMsgstr) != 1 || r2.Issues[0].SuggestMsgstr[0] != "t" {
		t.Errorf("ParseReviewJSON: got %#v", r2.Issues[0].SuggestMsgstr)
	}
}

func TestReportReviewMarkdownWrappedJSON(t *testing.T) {
	// JSON wrapped in markdown (common LLM output) - tests preprocessing
	validInMarkdown := "```json\n" + `{"total_entries": 5, "issues": [{"msgid": "x", "score": 2, "description": "d", "suggest_msgstr": ["s"]}]}` + "\n```"
	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir %s: %v", tmpDir, err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll po: %v", err)
	}
	ps := GetReviewPathSet("po")
	if err := os.WriteFile(ps.ResultJSON, []byte(validInMarkdown), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ps.BaseDir, "review-input.po"), []byte(minimalPoWithEntries(1)), 0644); err != nil {
		t.Fatalf("write po failed: %v", err)
	}
	result, err := GetReviewReport("po")
	if err != nil {
		t.Fatalf("GetReviewReport failed: %v", err)
	}
	// TotalEntries comes from the PO file (1 entry)
	totalEntries, err := result.GetTotalEntries()
	if err != nil {
		t.Fatalf("GetTotalEntries: %v", err)
	}
	if totalEntries != 1 {
		t.Errorf("expected TotalEntries 1 (from PO), got %d", totalEntries)
	}
	if len(result.Issues) != 1 {
		t.Errorf("expected 1 issue, got %d", len(result.Issues))
	}
}

func TestPrintReviewReportResult_IncludesIssueDetails(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir %s: %v", tmpDir, err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll po: %v", err)
	}
	ps := GetReviewPathSet("po")
	if err := os.WriteFile(filepath.Join(ps.BaseDir, "review-input.po"), []byte(minimalPoWithEntries(2)), 0644); err != nil {
		t.Fatalf("write po failed: %v", err)
	}
	reviewJSON := `{"total_entries":2,"issues":[{"msgid":"bad 1","score":2,"description":"desc2","suggest_msgstr":["fix2"]},{"msgid":"bad 0","msgstr":"original","score":0,"description":"desc0","suggest_msgstr":["fix0"]},{"msgid":"ok","score":3,"description":"desc3","suggest_msgstr":["fix3"]}]}`
	if err := os.WriteFile(ps.ResultJSON, []byte(reviewJSON), 0644); err != nil {
		t.Fatalf("write review-result.json: %v", err)
	}

	result, err := GetReviewReport("po")
	if err != nil {
		t.Fatalf("GetReviewReport failed: %v", err)
	}

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = oldStdout }()

	PrintReviewReportResult(result)
	_ = w.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(r)
	output := out.String()
	if !strings.Contains(output, "🔍 Review Report") || strings.Contains(output, "## ") {
		t.Fatalf("expected plain title line without '#', got: %s", output)
	}
	if !strings.Contains(output, "  - Review score:") || !strings.Contains(output, "  - Total entries:") {
		t.Fatalf("expected indented markdown list bullets, got: %s", output)
	}
	if !strings.Contains(output, "Issues (P0/P1/P2)") || strings.Contains(output, "### ") {
		t.Fatalf("expected plain issues section title without '#', got: %s", output)
	}
	if !strings.Contains(output, "  1. desc0\n") || !strings.Contains(output, "  2. desc2\n") {
		t.Fatalf("expected numbered descriptions, got: %s", output)
	}
	if !strings.Contains(output, "     - `severity: P0`") || !strings.Contains(output, "     - `severity: P2`") {
		t.Fatalf("expected severity as a sub-item, got: %s", output)
	}
	if !strings.Contains(output, "     - `msgid: \"bad 0\"`\n     - `msgstr: \"original\"`\n     - `suggest_msgstr: \"fix0\"`") {
		t.Fatalf("expected score<3 issue details in output, got: %s", output)
	}
	if strings.Contains(output, "desc3") || strings.Contains(output, `suggest_msgstr: "fix3"`) {
		t.Fatalf("did not expect score=3 issue in details, got: %s", output)
	}
}

func TestWrapPrefixValue_respectsWidth(t *testing.T) {
	prefix := "  - Report JSON: "
	cont := "    "
	long := strings.Repeat("abcdef ", 20) // many short tokens with spaces
	lines := wrapPrefixValue(prefix, cont, long, reviewReportWrapWidth)
	for _, ln := range lines {
		if utf8.RuneCountInString(ln) > reviewReportWrapWidth {
			t.Errorf("line longer than %d runes: %q", reviewReportWrapWidth, ln)
		}
	}
	if len(lines) < 2 {
		t.Fatalf("expected multiple lines for long value, got %d lines", len(lines))
	}
}

func TestPrintReviewReportResult_longDescriptionWrapped(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir %s: %v", tmpDir, err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll po: %v", err)
	}
	ps := GetReviewPathSet("po")
	if err := os.WriteFile(filepath.Join(ps.BaseDir, "review-input.po"), []byte(minimalPoWithEntries(1)), 0644); err != nil {
		t.Fatalf("write po failed: %v", err)
	}
	longDesc := strings.Repeat("word ", 30) // > 80 runes, breaks at spaces
	reviewJSON := `{"total_entries":1,"issues":[{"msgid":"x","score":0,"description":` + jsonString(longDesc) + `,"suggest_msgstr":["y"]}]}`
	if err := os.WriteFile(ps.ResultJSON, []byte(reviewJSON), 0644); err != nil {
		t.Fatalf("write review-result.json: %v", err)
	}
	result, err := GetReviewReport("po")
	if err != nil {
		t.Fatalf("GetReviewReport failed: %v", err)
	}
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = oldStdout }()
	PrintReviewReportResult(result)
	_ = w.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(r)
	output := out.String()
	for _, ln := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if utf8.RuneCountInString(ln) > reviewReportWrapWidth {
			t.Errorf("line exceeds %d runes: %q", reviewReportWrapWidth, ln)
		}
	}
}

func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// minimalGettextJSONWithEntries returns gettext JSON with n content entries.
func minimalGettextJSONWithEntries(n int) string {
	entries := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := "entry" + string(rune('a'+i%26))
		entries = append(entries, `{"msgid":`+jsonString(id)+`,"msgstr":[""]}`)
	}
	return `{"header_comment":"","header_meta":"Content-Type: text/plain; charset=UTF-8\n","entries":[` +
		strings.Join(entries, ",") + `]}`
}

func TestGetReviewPathSet_PreferJSONOverPO(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	t.Run("neither exists defaults to json", func(t *testing.T) {
		ps := GetReviewPathSet("po")
		if !strings.HasSuffix(ps.InputPO, "review-input.json") {
			t.Errorf("InputPO = %q, want .../review-input.json", ps.InputPO)
		}
		if !strings.HasSuffix(ps.OutputPO, "review-output.json") {
			t.Errorf("OutputPO = %q, want .../review-output.json", ps.OutputPO)
		}
	})

	t.Run("json preferred when both exist", func(t *testing.T) {
		if err := os.WriteFile("po/review-input.po", []byte(minimalPoWithEntries(1)), 0644); err != nil {
			t.Fatalf("write po: %v", err)
		}
		if err := os.WriteFile("po/review-input.json", []byte(minimalGettextJSONWithEntries(1)), 0644); err != nil {
			t.Fatalf("write json: %v", err)
		}
		if err := os.WriteFile("po/review-output.po", []byte(minimalPoWithEntries(1)), 0644); err != nil {
			t.Fatalf("write output po: %v", err)
		}
		if err := os.WriteFile("po/review-output.json", []byte(minimalGettextJSONWithEntries(1)), 0644); err != nil {
			t.Fatalf("write output json: %v", err)
		}
		ps := GetReviewPathSet("po")
		if !strings.HasSuffix(ps.InputPO, "review-input.json") {
			t.Errorf("InputPO = %q, want .../review-input.json", ps.InputPO)
		}
		if !strings.HasSuffix(ps.OutputPO, "review-output.json") {
			t.Errorf("OutputPO = %q, want .../review-output.json", ps.OutputPO)
		}
	})

	t.Run("json input implies json output default", func(t *testing.T) {
		_ = os.Remove("po/review-input.po")
		_ = os.Remove("po/review-output.po")
		_ = os.Remove("po/review-output.json")
		if err := os.WriteFile("po/review-input.json", []byte(minimalGettextJSONWithEntries(1)), 0644); err != nil {
			t.Fatalf("write json: %v", err)
		}
		ps := GetReviewPathSet("po")
		if !strings.HasSuffix(ps.InputPO, "review-input.json") {
			t.Errorf("InputPO = %q, want .../review-input.json", ps.InputPO)
		}
		if !strings.HasSuffix(ps.OutputPO, "review-output.json") {
			t.Errorf("OutputPO = %q, want .../review-output.json", ps.OutputPO)
		}
	})
}

func TestGetReviewReport_JSONInputAndOutput(t *testing.T) {
	review := &ReviewResult{
		TotalEntries: 2,
		Issues: []ReviewIssue{
			{MsgID: "entrya", Score: 0, Description: "fix", SuggestMsgstr: []string{"修好"}},
		},
	}
	data, err := json.Marshal(review)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	tmpDir := t.TempDir()
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWd) }()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	if err := os.MkdirAll("po", 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile("po/review-input.json", []byte(minimalGettextJSONWithEntries(2)), 0644); err != nil {
		t.Fatalf("write input json: %v", err)
	}
	if err := os.WriteFile("po/review-result.json", data, 0644); err != nil {
		t.Fatalf("write result: %v", err)
	}

	result, err := GetReviewReport("po")
	if err != nil {
		t.Fatalf("GetReviewReport: %v", err)
	}
	total, err := result.GetTotalEntries()
	if err != nil {
		t.Fatalf("GetTotalEntries: %v", err)
	}
	if total != 2 {
		t.Errorf("TotalEntries = %d, want 2", total)
	}
	applied, err := result.GetAppliedFile()
	if err != nil {
		t.Fatalf("GetAppliedFile: %v", err)
	}
	if !strings.HasSuffix(applied, "review-output.json") {
		t.Errorf("AppliedFile = %q, want .../review-output.json", applied)
	}
	outData, err := os.ReadFile(applied)
	if err != nil {
		t.Fatalf("read applied: %v", err)
	}
	if !strings.Contains(string(outData), "修好") {
		t.Errorf("output JSON missing applied suggestion; got:\n%s", outData)
	}
	// Prefer json over po when both exist for source count
	if err := os.WriteFile("po/review-input.po", []byte(minimalPoWithEntries(9)), 0644); err != nil {
		t.Fatalf("write po: %v", err)
	}
	result2, err := GetReviewReport("po")
	if err != nil {
		t.Fatalf("GetReviewReport with both: %v", err)
	}
	total2, err := result2.GetTotalEntries()
	if err != nil {
		t.Fatalf("GetTotalEntries: %v", err)
	}
	if total2 != 2 {
		t.Errorf("with both formats, TotalEntries = %d, want 2 from json", total2)
	}
}
