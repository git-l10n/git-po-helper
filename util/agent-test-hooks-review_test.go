package util

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentTestReviewSnapshot(t *testing.T) {
	dir := t.TempDir()
	ps := GetReviewPathSet(dir)
	input := []byte("msgid \"hello\"\nmsgstr \"bonjour\"\n")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(ps.InputPO, input)
	context := &ReviewContext{
		State: ReviewContextBound, OldFile: "old.po", NewFile: "new.po",
		OldSourceDigest: reviewDigest(input), NewSourceDigest: reviewDigest(input),
		InputFile: filepath.Base(ps.InputPO), InputFormat: "po", InputDigest: reviewDigest(input),
	}
	if err := SaveReviewContext(ps.ContextJSON, context); err != nil {
		t.Fatal(err)
	}
	result := &ReviewResult{}
	result.SetReviewSource(ps.InputPO)
	ctx := &AgentRunContext{Target: &CompareTarget{NewFile: dir}, Result: &AgentRunResult{ReviewResult: result}}
	hooks := agentTestHooksReview{}
	for _, test := range []struct {
		name string
		ctx  *AgentRunContext
	}{
		{"agent failure", &AgentRunContext{Target: ctx.Target, Result: &AgentRunResult{Error: errors.New("agent failed"), ReviewResult: result}}},
		{"post-check failure", &AgentRunContext{Target: ctx.Target, Result: ctx.Result, PostCheckResult: &PostCheckResult{Error: errors.New("incomplete")}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := hooks.ValidateAfterPostCheck(test.ctx, nil); err != nil || test.ctx.reviewSnapshot != nil {
				t.Fatalf("failed run snapshot = %+v, error = %v", test.ctx.reviewSnapshot, err)
			}
		})
	}
	if err := hooks.ValidateAfterPostCheck(ctx, nil); err != nil {
		t.Fatal(err)
	}
	snapshot := ctx.reviewSnapshot
	if snapshot == nil || snapshot.err != nil {
		t.Fatalf("invalid snapshot: %+v", snapshot)
	}
	if count, err := result.GetTotalEntries(); err != nil || count != 1 {
		t.Fatalf("initial statistics = %d, %v", count, err)
	}

	write(filepath.Join(dir, "review-input.json"), []byte("[]"))
	write(filepath.Join(dir, "review-output.json"), []byte("[]"))
	if err := hooks.CleanupBeforeLoop(ctx, 2, 2); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"review-input.po", "review-input.json", "review-output.json", "review-context.json"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still active: %v", name, err)
		}
		backup, err := filepath.Glob(path + ".*")
		if err != nil || len(backup) != 1 {
			t.Fatalf("backup for %s = %v, %v", name, backup, err)
		}
	}
	otherInput := []byte("msgid \"other\"\nmsgstr \"autre\"\n\nmsgid \"more\"\nmsgstr \"plus\"\n")
	write(ps.InputPO, otherInput)
	context.NewFile, context.InputDigest = "other.po", reviewDigest(otherInput)
	if err := SaveReviewContext(ps.ContextJSON, context); err != nil {
		t.Fatal(err)
	}
	if string(snapshot.input) != string(input) || snapshot.context.NewFile != "new.po" || snapshot.context.InputDigest != reviewDigest(input) {
		t.Fatalf("snapshot changed after next round: %+v", snapshot)
	}
	if count, err := result.GetTotalEntries(); err != nil || count != 1 {
		t.Fatalf("snapshotted statistics = %d, %v", count, err)
	}
}

func TestAggregateReviewTestRuns(t *testing.T) {
	for _, mode := range []string{"last failed", "last successful", "different input", "different source", "no successes", "review directory moved"} {
		t.Run(mode, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "review")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			paths := GetReviewPathSet(dir)
			input := []byte("msgid \"hello\"\nmsgstr \"bonjour\"\n")
			write := func(path string, data []byte) {
				t.Helper()
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			run := func(number, score int, data []byte, source string, runErr error) TestRunResult {
				t.Helper()
				write(paths.InputPO, data)
				context := &ReviewContext{
					State: ReviewContextBound, OldFile: "old.po", NewFile: "new.po",
					OldSourceDigest: reviewDigest([]byte(source)), NewSourceDigest: reviewDigest(input),
					InputFile: filepath.Base(paths.InputPO), InputFormat: "po", InputDigest: reviewDigest(data),
				}
				if err := SaveReviewContext(paths.ContextJSON, context); err != nil {
					t.Fatal(err)
				}
				review := &ReviewResult{Issues: []ReviewIssue{{MsgID: "hello", Score: score, SuggestMsgstr: []string{"salut"}}}}
				review.SetReviewSource(paths.InputPO)
				result := AgentRunResult{ReviewResult: review, Error: runErr}
				ctx := &AgentRunContext{Target: &CompareTarget{NewFile: dir}, Result: &result}
				if err := (agentTestHooksReview{}).ValidateAfterPostCheck(ctx, nil); err != nil {
					t.Fatal(err)
				}
				return TestRunResult{RunNumber: number, AgentRunResult: result, Ctx: ctx}
			}
			agentError := errors.New("agent failed")
			first := run(1, 3, input, "original", nil)
			second := run(2, 2, input, "original", nil)
			last := run(3, 1, input, "original", nil)
			other := []byte("msgid \"other\"\nmsgstr \"autre\"\n")
			switch mode {
			case "last failed":
				last = run(3, 1, other, "changed", agentError)
			case "different input":
				last = run(3, 1, other, "original", nil)
			case "different source":
				last = run(3, 1, input, "changed", nil)
			case "no successes":
				first = run(1, 3, input, "original", agentError)
				second = run(2, 2, input, "original", agentError)
				last = run(3, 1, other, "changed", agentError)
			}
			stalePaths := append(reviewTestIntermediatePaths(paths), paths.ReviewResultJSONPath(1),
				filepath.Join(dir, "review-input.json"), filepath.Join(dir, "review-output.json"))
			for _, path := range stalePaths {
				write(path, []byte("last round"))
			}
			if mode == "review directory moved" {
				const neighbor = "unrelated review"
				neighborPath := GetReviewPathSet(parent).ResultJSON
				write(neighborPath, []byte(neighbor))
				if err := os.Rename(dir, filepath.Join(parent, "moved")); err != nil {
					t.Fatal(err)
				}
				last.Error = agentError
				got, err := (agentTestHooksReview{}).PostProcess([]TestRunResult{first, second, last}, nil)
				if got != nil || !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("missing directory: result=%v, error=%v", got, err)
				}
				if data, err := os.ReadFile(neighborPath); err != nil || string(data) != neighbor {
					t.Fatalf("parent review changed: %q, %v", data, err)
				}
				return
			}
			got, err := (agentTestHooksReview{}).PostProcess([]TestRunResult{first, second, last}, nil)
			if strings.HasPrefix(mode, "different") {
				if err == nil || got != nil || !Exist(paths.ReviewResultJSONPath(1)) || Exist(paths.ResultJSON) {
					t.Fatalf("mismatched runs changed artifacts: result=%v, error=%v", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			aggregate := got.(*ReviewPostResult).Aggregated
			if mode == "no successes" {
				if aggregate != nil || Exist(paths.ResultJSON) {
					t.Fatal("no successful rounds should produce no aggregate")
				}
				return
			}
			score := 1
			if mode == "last failed" {
				score = 2
			}
			if aggregate == nil || len(aggregate.Issues) != 1 || aggregate.Issues[0].Score != score ||
				aggregate.Context == nil || aggregate.Context.InputDigest != reviewDigest(input) {
				t.Fatalf("unexpected aggregate: %+v", aggregate)
			}
			archives, err := filepath.Glob(filepath.Join(dir, "review-archive-*"))
			if err != nil || len(archives) != 1 {
				t.Fatalf("unexpected archives: %v (%v)", archives, err)
			}
			for _, path := range stalePaths {
				if Exist(path) || !Exist(filepath.Join(archives[0], filepath.Base(path))) {
					t.Fatalf("stale path was not archived: %s", path)
				}
			}
			report, err := GetReviewReport(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Issues) != 1 || report.Issues[0].Score != score ||
				report.Context == nil || report.Context.InputDigest != reviewDigest(input) {
				t.Fatalf("unexpected reread report: %+v", report)
			}
		})
	}
}
