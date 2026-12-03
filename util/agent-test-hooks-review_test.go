package util

import (
	"errors"
	"os"
	"path/filepath"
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
