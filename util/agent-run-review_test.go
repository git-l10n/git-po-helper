package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/config"
	"github.com/git-l10n/git-po-helper/repository"
)

func promptReviewConfig(script string) *config.AgentConfig {
	return &config.AgentConfig{Agents: map[string]config.AgentEntry{
		"mock": {Kind: config.AgentKindEcho, Cmd: []string{
			"sh", "-c", script, "mock", "{{.source}}", "{{.prompt}}",
		}},
	}}
}

const writePromptReview = `set -e
dir=$(dirname "$1")
cp "$1" "$dir/review-input.po"
printf '%s' '{"issues":[]}' > "$dir/review-result.json"`

func TestPromptReviewBinding(t *testing.T) {
	for _, tc := range []struct {
		name, script, state string
		fail                bool
	}{
		{"success", writePromptReview, ReviewContextBound, false},
		{"wrong input", writePromptReview + `
cp "${1%/*}/old.po" "${1%/*}/review-input.po"`, ReviewContextPreparing, true},
		{"source changed", writePromptReview + `
cp "${1%/*}/old.po" "$1"`, ReviewContextPreparing, true},
		{"interrupted", writePromptReview + "\nexit 77", ReviewContextPreparing, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			result, err := RunAgentReviewPromptOrchestration(promptReviewConfig(tc.script), "mock", target)
			if (err != nil) != tc.fail || !result.AgentExecuted || (result.ReviewResult == nil) != tc.fail {
				t.Fatalf("review: %+v, %v", result, err)
			}
			context, err := LoadReviewContext(paths.ContextJSON)
			if err != nil || context.State != tc.state {
				t.Fatalf("context: %+v, %v", context, err)
			}
			if tc.name == "interrupted" {
				result, err = RunAgentReviewPromptOrchestration(promptReviewConfig("exit 0"), "mock", target)
				if err != nil || result.ReviewResult == nil || result.ReviewResult.Context == nil {
					t.Fatalf("recovery: %+v, %v", result, err)
				}
			}
		})
	}
}

func TestPromptReviewRetainsExistingContext(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		target, paths := lifecycleFixture(t)
		if legacy {
			writeLifecycleFile(t, paths.InputPO, reviewNewTranslation)
		}
		result, err := RunAgentReviewPromptOrchestration(promptReviewConfig(writePromptReview), "mock", target)
		if err != nil || (result.ReviewResult.Context == nil) != legacy {
			t.Fatalf("review (legacy=%t): %+v, %v", legacy, result, err)
		}
		if legacy {
			continue
		}
		context, err := os.ReadFile(paths.ContextJSON)
		if err != nil {
			t.Fatal(err)
		}
		script := `set -e
printf '\n# modified after binding\n' >> "${1%/*}/review-input.po"`
		result, err = RunAgentReviewPromptOrchestration(promptReviewConfig(script), "mock", target)
		if err == nil || !result.AgentExecuted || result.ReviewResult != nil {
			t.Fatalf("accepted changed input: %+v, %v", result, err)
		}
		if got, err := os.ReadFile(paths.ContextJSON); err != nil || string(got) != string(context) {
			t.Fatalf("rewrote bound context: %q, %v", got, err)
		}
	}
}

func TestPromptReviewRejectsContextAddedToLegacyInput(t *testing.T) {
	target, paths := lifecycleFixture(t)
	writeLifecycleFile(t, paths.InputPO, reviewNewTranslation)
	_, context, err := prepareReviewSourceContext(target)
	if err != nil {
		t.Fatal(err)
	}
	context.State = ReviewContextBound
	context.InputFile = filepath.Base(paths.InputPO)
	context.InputFormat = "po"
	context.InputDigest = reviewDigest([]byte(reviewNewTranslation))
	stagedContext := filepath.Join(paths.BaseDir, "agent-context.json")
	if err := SaveReviewContext(stagedContext, context); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(stagedContext)
	if err != nil {
		t.Fatal(err)
	}
	script := writePromptReview + `
cp "$dir/agent-context.json" "$dir/review-context.json"`
	result, err := RunAgentReviewPromptOrchestration(promptReviewConfig(script), "mock", target)
	if err == nil || !strings.Contains(err.Error(), "unexpected review context") ||
		!strings.Contains(err.Error(), "archive") || !result.AgentExecuted || result.ReviewResult != nil {
		t.Fatalf("accepted unexpected context: %+v, %v", result, err)
	}
	for path, want := range map[string]string{
		paths.ContextJSON: string(data), paths.InputPO: reviewNewTranslation, paths.ResultJSON: `{"issues":[]}`,
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("changed artifact %s: %q, %v", path, got, err)
		}
	}
}

func TestPromptReviewUsesFrozenRevisions(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, gitTestEnv()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init")
	git("config", "user.name", "Review Test")
	git("config", "user.email", "review@example.com")
	file := filepath.Join(dir, "xx.po")
	writeLifecycleFile(t, file, reviewOldTranslation)
	git("add", "xx.po")
	git("-c", "commit.gpgSign=false", "commit", "-m", "initial")
	git("tag", "old-tip")
	base := git("rev-parse", "HEAD")
	writeLifecycleFile(t, file, reviewNewTranslation)
	git("add", "xx.po")
	git("-c", "commit.gpgSign=false", "commit", "-m", "change")
	git("tag", "new-tip")
	head := git("rev-parse", "HEAD")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	repository.OpenRepository(dir)
	t.Cleanup(func() {
		_ = os.Chdir(wd)
		repository.OpenRepository(".")
	})
	target := &CompareTarget{OldFile: file, NewFile: file, OldCommit: "old-tip", NewCommit: "new-tip"}
	script := writePromptReview + `
printf '%s' "$2" > ./prompt.txt`
	result, err := RunAgentReviewPromptOrchestration(promptReviewConfig(script), "mock", target)
	if err != nil || result.ReviewResult == nil || result.ReviewResult.Context == nil {
		t.Fatalf("review: %+v, %v", result, err)
	}
	prompt, err := os.ReadFile(filepath.Join(dir, "prompt.txt"))
	if err != nil || !strings.Contains(string(prompt), base+".."+head) || strings.Contains(string(prompt), "-tip") {
		t.Fatalf("expected fixed revisions in prompt: %q, %v", prompt, err)
	}
}
