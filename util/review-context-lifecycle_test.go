package util

import (
	"bytes"
	"errors"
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
	if checks := first.checks(); checks == nil || checks.Warning != "" ||
		len(checks.Risks) != 1 || checks.Risks[0].MsgID != "File" {
		t.Fatalf("expected the repository template to flag File: %+v", checks)
	}
	writeLifecycleFile(t, potPath, "msgid \"File\"\nmsgstr \"\"\n")
	retry, err := prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, paths.InputPO, reviewNewTranslation)
	if err := retry.finish(); err != nil {
		t.Fatal(err)
	}
	resumed, err := prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	if checks := resumed.checks(); checks == nil || checks.Warning != "" ||
		len(checks.Risks) != 1 || checks.Risks[0].MsgID != "File" {
		t.Fatalf("expected original checks after recovery and binding: %+v", checks)
	}
}

func TestReviewPreparationStates(t *testing.T) {
	for _, tc := range []struct {
		name, state, input, want string
		other, mismatch          bool
	}{
		{name: "new", want: ReviewContextPreparing},
		{name: "legacy", input: reviewNewTranslation, other: true},
		{name: "legacy orphan", other: true, want: "error"},
		{name: "orphan preparing", state: ReviewContextPreparing, mismatch: true, want: ReviewContextPreparing},
		{name: "recover without other artifacts", state: ReviewContextPreparing, input: reviewNewTranslation, want: ReviewContextBound},
		{name: "recover with other artifacts", state: ReviewContextPreparing, input: reviewNewTranslation, other: true, want: ReviewContextBound},
		{name: "preparing wrong input", state: ReviewContextPreparing, input: reviewOldTranslation, want: "error"},
		{name: "preparing wrong source", state: ReviewContextPreparing, input: reviewNewTranslation, mismatch: true, want: "error"},
		{name: "preparing orphan batch", state: ReviewContextPreparing, other: true, want: "error"},
		{name: "bound orphan batch", state: ReviewContextBound, other: true, want: "error"},
		{name: "orphan bound", state: ReviewContextBound, want: ReviewContextPreparing},
		{name: "bound resume", state: ReviewContextBound, input: reviewNewTranslation, other: true, want: ReviewContextBound},
		{name: "bound wrong source", state: ReviewContextBound, input: reviewNewTranslation, mismatch: true, want: "error"},
		{name: "bound wrong input", state: ReviewContextBound, input: reviewOldTranslation, want: "error"},
		{name: "damaged context", state: "invalid", input: reviewNewTranslation, want: "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			_, sidecar, err := prepareReviewSourceContext(target)
			if err != nil {
				t.Fatal(err)
			}
			if tc.mismatch {
				sidecar.NewFile = "different.po"
			}
			if tc.state == ReviewContextBound {
				sidecar.State, sidecar.InputFile, sidecar.InputFormat = tc.state, filepath.Base(paths.InputPO), "po"
				sidecar.InputDigest = reviewDigest([]byte(reviewNewTranslation))
			}
			switch tc.state {
			case ReviewContextPreparing, ReviewContextBound:
				if err := SaveReviewContext(paths.ContextJSON, sidecar); err != nil {
					t.Fatal(err)
				}
			case "invalid":
				writeLifecycleFile(t, paths.ContextJSON, "{")
			}
			if tc.input != "" {
				writeLifecycleFile(t, paths.InputPO, tc.input)
			}
			batch := paths.ReviewResultJSONPath(3)
			if tc.other {
				writeLifecycleFile(t, batch, "original batch")
			}
			before, _ := os.ReadFile(paths.ContextJSON)

			prep, err := prepareReview(target, paths)
			after, _ := os.ReadFile(paths.ContextJSON)
			switch tc.want {
			case "error":
				if err == nil || !strings.Contains(err.Error(), "archive") || !bytes.Equal(before, after) {
					t.Fatalf("expected archived-artifact diagnostic and untouched context, got %v", err)
				}
			case "":
				if err != nil || prep.context != nil || after != nil || prep.finish() != nil {
					t.Fatalf("legacy preparation: %+v, %v", prep, err)
				}
			default:
				if err != nil || prep.context.State != tc.want || prep.context.NewFile != target.NewFile {
					t.Fatalf("preparation: %+v, %v", prep, err)
				}
				if tc.state != "" && tc.input != "" && prep.checks() != nil {
					t.Fatal("resuming an older review added a check snapshot")
				}
				if tc.state == ReviewContextBound && tc.input != "" && !bytes.Equal(before, after) {
					t.Fatal("bound context was rewritten")
				}
			}
			for path, want := range map[string]string{paths.InputPO: tc.input, batch: "original batch"} {
				if (path == batch && !tc.other) || want == "" {
					continue
				}
				if got, err := os.ReadFile(path); err != nil || string(got) != want {
					t.Fatalf("artifact %s was changed: %q, %v", path, got, err)
				}
			}
		})
	}
}

func TestReviewPreparationUnusableLegacyInput(t *testing.T) {
	for _, name := range []string{"dangling PO", "dangling JSON", "directory"} {
		t.Run(name, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			input := paths.InputPO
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
			if _, err := os.Lstat(paths.ContextJSON); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected no context, got %v", err)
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
	if err := prep.finish(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing input after preparing, got %v", err)
	}
	prep, err = prepareReview(target, paths)
	if err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, paths.InputPO, reviewNewTranslation)
	writeLifecycleFile(t, target.OldFile, reviewNewTranslation)
	if err := prep.finish(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("expected source mismatch, got %v", err)
	}
	saved, err := LoadReviewContext(paths.ContextJSON)
	if err != nil || saved.State != ReviewContextPreparing {
		t.Fatalf("failed verification changed sidecar: %+v, %v", saved, err)
	}
	writeLifecycleFile(t, target.OldFile, reviewOldTranslation)
	if err := prep.finish(); err != nil {
		t.Fatal(err)
	}
	if prep.context.State != ReviewContextBound || prep.context.InputDigest != reviewDigest([]byte(reviewNewTranslation)) {
		t.Fatalf("unexpected input binding: %+v", prep.context)
	}
	writeLifecycleFile(t, paths.InputPO, "# comment changed\n"+reviewNewTranslation)
	if err := prep.finish(); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("expected modified bound input to fail, got %v", err)
	}
}
