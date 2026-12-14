package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/git-l10n/git-po-helper/config"
)

func localReviewConfig(script string) *config.AgentConfig {
	return &config.AgentConfig{
		Prompt: config.PromptConfig{LocalOrchestrationReview: "Review {{.source}}"},
		Agents: map[string]config.AgentEntry{
			"mock": {Kind: config.AgentKindEcho, Cmd: []string{"sh", "-c", script, "mock", "{{.dest}}"}},
		},
	}
}

func TestLocalReviewResumesEmbeddedJSON(t *testing.T) {
	target, paths := lifecycleFixture(t)
	if _, err := prepareReview(target, paths); err != nil {
		t.Fatal(err)
	}
	cfg := localReviewConfig(`set -e
grep -q '"schema_version": 1' "${1%/*}/review-input.json"
printf '%s' '{"issues":[]}' > "$1"`)
	result, err := RunAgentReviewLocalOrchestration(cfg, "mock", target, 1)
	if err != nil || result.ReviewResult == nil || result.ReviewResult.Context == nil {
		t.Fatalf("JSON review: %+v, %v", result, err)
	}
	if result.ReviewResult.Context.ValidateInput(paths.InputPO) != nil || !Exist(paths.ReviewResultJSONPath(1)) {
		t.Fatalf("expected JSON binding and batch, got %+v", result.ReviewResult)
	}
}

func TestLocalReviewBindsAndResumes(t *testing.T) {
	target, paths := lifecycleFixture(t)
	cfg := localReviewConfig(`set -e
test -s "${1%/*}/review-input.json"
grep -q '"input_digest": "sha256:' "${1%/*}/review-input.json"
grep -q '"entries":' "${1%/*}/review-todo.json"
! grep -Eq '"schema_version"|"context"' "${1%/*}/review-todo.json"
printf '%s' '{"issues":[]}' > "$1"`)
	result, err := RunAgentReviewLocalOrchestration(cfg, "mock", target, 1)
	if err != nil || result.ReviewResult == nil || result.ReviewResult.Context == nil {
		t.Fatalf("new review: %+v, %v", result, err)
	}
	if result.ReviewResult.Context.NewFile != target.NewFile || !Exist(paths.ReviewResultJSONPath(1)) {
		t.Fatalf("expected bound report and a completed batch: %+v", result.ReviewResult)
	}
	context, err := os.ReadFile(paths.InputPO)
	if err != nil {
		t.Fatal(err)
	}
	result, err = RunAgentReviewLocalOrchestration(localReviewConfig("exit 77"), "mock", target, 1)
	if err != nil || result.ReviewResult == nil || result.ReviewResult.Context == nil {
		t.Fatalf("resume: %+v, %v", result, err)
	}
	if got, err := os.ReadFile(paths.InputPO); err != nil || string(got) != string(context) {
		t.Fatalf("resume rewrote context: %q, %v", got, err)
	}
	batch := paths.ReviewResultJSONPath(1)
	before, err := os.ReadFile(batch)
	if err != nil {
		t.Fatal(err)
	}
	tamperReviewCatalog(t, paths.InputPO)
	if _, err := RunAgentReviewLocalOrchestration(cfg, "mock", target, 1); err == nil || !strings.Contains(err.Error(), "archive") {
		t.Fatalf("accepted tampered input: %v", err)
	}
	if got, err := os.ReadFile(batch); err != nil || string(got) != string(before) {
		t.Fatalf("tampered input changed existing batch: %q, %v", got, err)
	}
}

func TestLocalReviewPreservesCompletedBatches(t *testing.T) {
	for _, name := range []string{"newer input", "missing pending"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			cfg := localReviewConfig(`printf '%s' '{"issues":[]}' > "$1"`)
			if _, err := RunAgentReviewLocalOrchestration(cfg, "mock", target, 1); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(paths.ResultJSON); err != nil {
				t.Fatal(err)
			}
			firstBatch := paths.ReviewResultJSONPath(1)
			original, err := os.ReadFile(firstBatch)
			if err != nil {
				t.Fatal(err)
			}
			if name == "newer input" {
				writeLifecycleFile(t, paths.PendingPO, reviewNewTranslation)
				newer := time.Now().Add(time.Hour)
				if err := os.Chtimes(paths.InputPO, newer, newer); err != nil {
					t.Fatal(err)
				}
				if _, err := RunAgentReviewLocalOrchestration(cfg, "mock", target, 1); err != nil {
					t.Fatal(err)
				}
				if !Exist(paths.ReviewResultJSONPath(2)) {
					t.Fatal("expected next batch to be written")
				}
			} else {
				if err := os.Remove(paths.PendingPO); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(paths.ReviewBatchTxtPath()); err != nil {
					t.Fatal(err)
				}
				result, err := RunAgentReviewLocalOrchestration(cfg, "mock", target, 1)
				if err == nil || !strings.Contains(err.Error(), "archive") || result.AgentExecuted || Exist(paths.PendingPO) {
					t.Fatalf("expected archive diagnostic without restarting: %+v, %v", result, err)
				}
			}
			if got, err := os.ReadFile(firstBatch); err != nil || string(got) != string(original) {
				t.Fatalf("completed batch changed: %q, %v", got, err)
			}
		})
	}
}

func TestLocalReviewPreparationFailureAndLegacyResume(t *testing.T) {
	for _, name := range []string{"missing source", "orphan batch", "legacy"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			batch := paths.ReviewResultJSONPath(1)
			switch name {
			case "missing source":
				if err := os.Remove(target.OldFile); err != nil {
					t.Fatal(err)
				}
			case "orphan batch":
				writeLifecycleFile(t, batch, "preserve")
			case "legacy":
				writeLifecycleFile(t, filepath.Join(paths.BaseDir, "review-input.po"), reviewNewTranslation)
				writeLifecycleFile(t, paths.ResultJSON, `{"issues":[]}`)
			}
			result, err := RunAgentReviewLocalOrchestration(localReviewConfig("exit 77"), "mock", target, 1)
			if name == "legacy" {
				if err != nil || result.ReviewResult == nil || result.ReviewResult.Context != nil {
					t.Fatalf("legacy review: %+v, %v", result, err)
				}
			} else if err == nil || result.AgentExecuted {
				t.Fatalf("expected preparation failure before agent: %+v, %v", result, err)
			}
			if name != "legacy" && Exist(paths.InputPO) {
				t.Fatal("failed preparation wrote a review input")
			}
			if name == "orphan batch" {
				if got, err := os.ReadFile(batch); err != nil || string(got) != "preserve" {
					t.Fatalf("orphan batch changed: %q, %v", got, err)
				}
			}
		})
	}
}
