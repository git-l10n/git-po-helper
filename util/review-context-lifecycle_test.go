package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/repository"
)

const (
	reviewOldTranslation = "msgid \"File\"\nmsgstr \"Old\"\n"
	reviewNewTranslation = "msgid \"File\"\nmsgstr \"New\"\n"
)

func writeLifecycleFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func lifecycleFixture(t *testing.T) (*CompareTarget, ReviewPathSet) {
	t.Helper()
	dir := t.TempDir()
	target := &CompareTarget{OldFile: filepath.Join(dir, "old.po"), NewFile: filepath.Join(dir, "new.po")}
	writeLifecycleFile(t, target.OldFile, reviewOldTranslation)
	writeLifecycleFile(t, target.NewFile, reviewNewTranslation)
	return target, GetReviewPathSet(dir)
}

func TestReviewPreparationPreservesChecks(t *testing.T) {
	target, paths := lifecycleFixture(t)
	initRepo := exec.Command("git", "init", paths.BaseDir)
	if output, err := initRepo.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	repository.OpenRepository(paths.BaseDir)
	t.Cleanup(func() { repository.OpenRepository(".") })
	potPath := filepath.Join(paths.BaseDir, PoDir, GitPot)
	if err := os.Mkdir(filepath.Dir(potPath), 0755); err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, potPath, "msgid \"Different\"\nmsgstr \"\"\n")

	first, err := prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	precheck, checksOnly, err := first.beginPrecheck(&AgentRunResult{})
	if err != nil || checksOnly || precheck == nil || precheck.Warning != "" ||
		len(precheck.Risks) != 1 || precheck.Risks[0].MsgID != "File" {
		t.Fatalf("expected the repository template to flag File: %+v, %v", precheck, err)
	}
	if err := saveReviewJSON(&ReviewResult{Precheck: precheck}, paths.ResultJSON); err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, potPath, "msgid \"File\"\nmsgstr \"\"\n")
	retry, err := prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := retry.finish(); err != nil {
		t.Fatal(err)
	}
	resumed, err := prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	checks, _, err := resumed.beginPrecheck(&AgentRunResult{})
	if err != nil || checks == nil || checks.Warning != "" ||
		len(checks.Risks) != 1 || checks.Risks[0].MsgID != "File" {
		t.Fatalf("expected original checks after recovery and binding: %+v, %v", checks, err)
	}
}

func TestReviewPreparationResumesOrdinaryInputs(t *testing.T) {
	for _, format := range []string{"po", "json"} {
		t.Run(format, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			input := filepath.Join(paths.BaseDir, "review-input."+format)
			if err := PrepareReviewData("", target.OldFile, "", target.NewFile, input, false, format == "json", false); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			prep, err := prepareReview(target, GetReviewPathSet(paths.BaseDir))
			if err != nil {
				t.Fatal(err)
			}
			if prep.context != nil || prep.selectedInput() != input || prep.finish() != nil {
				t.Fatalf("ordinary review preparation: %+v", prep)
			}
			after, err := os.ReadFile(input)
			if err != nil || string(after) != string(before) {
				t.Fatalf("ordinary input was changed: %v", err)
			}
		})
	}
}

func TestReviewPreparationUnusableLegacyInput(t *testing.T) {
	for _, name := range []string{"dangling PO", "dangling JSON", "directory"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			input := filepath.Join(paths.BaseDir, "review-input.po")
			if name == "dangling JSON" {
				input = filepath.Join(paths.BaseDir, "review-input.json")
			}
			missing := filepath.Join(paths.BaseDir, "missing")
			if name == "directory" {
				if err := os.Mkdir(input, 0755); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Symlink(missing, input); err != nil {
				t.Fatal(err)
			}
			batch := paths.ReviewResultJSONPath(3)
			writeLifecycleFile(t, batch, "original batch")
			writeLifecycleFile(t, paths.ResultJSON, "original result")

			if _, err := prepareReview(target, paths); err == nil || !strings.Contains(err.Error(), "archive") {
				t.Fatalf("expected archive diagnostic, got %v", err)
			}
			for path, want := range map[string]string{batch: "original batch", paths.ResultJSON: "original result"} {
				if got, err := os.ReadFile(path); err != nil || string(got) != want {
					t.Fatalf("artifact %s changed: %q, %v", path, got, err)
				}
			}

			if name == "directory" {
				if info, err := os.Stat(input); err != nil || !info.IsDir() {
					t.Fatalf("input directory changed: %v, %v", info, err)
				}
			} else if got, err := os.Readlink(input); err != nil || got != missing {
				t.Fatalf("input link changed: %q, %v", got, err)
			}
		})
	}
}

func TestReviewPreparationAssociatedArtifacts(t *testing.T) {
	for _, name := range []string{"review-output.po", "review-output.json", "review-pending.po",
		"review-todo.json", "review-done.json", "review-batch.txt", "review-result.json", "review-result-1.json"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			writeLifecycleFile(t, filepath.Join(paths.BaseDir, name), "preserve")
			if _, err := prepareReview(target, paths); err == nil || !strings.Contains(err.Error(), "archive") {
				t.Fatalf("orphan %s: %v", name, err)
			}
		})
	}
}

func TestReviewPreparationFinish(t *testing.T) {
	target, paths := lifecycleFixture(t)
	prep, err := prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, target.OldFile, reviewNewTranslation)
	if err := prep.finish(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("expected source mismatch, got %v", err)
	}

	writeLifecycleFile(t, target.OldFile, reviewOldTranslation)
	if err := prep.finish(); err != nil {
		t.Fatal(err)
	}
	if prep.context.ValidateInput(paths.InputPO) != nil {
		t.Fatalf("unexpected input binding: %+v", prep.context)
	}
	tamperReviewCatalog(t, paths.InputPO)
	if err := prep.finish(); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("expected modified bound input to fail, got %v", err)
	}
}
