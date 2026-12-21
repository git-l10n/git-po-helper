package cmd

import (
	"os"
	"os/exec"
	"testing"

	"github.com/git-l10n/git-po-helper/repository"
)

func TestPrerequisiteExitCode(t *testing.T) {
	path := os.Getenv("PATH")
	defer os.Setenv("PATH", path)
	if err := os.Setenv("PATH", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	root := rootCmd.Command()
	err := root.PersistentPreRunE(root, nil)
	if ExitCode(err) != 2 || err.Error() != "git is not installed" {
		t.Fatalf("missing Git: got %v with code %d", err, ExitCode(err))
	}
}

func TestRepositoryDiscoveryFailure(t *testing.T) {
	dir := t.TempDir()
	defer repository.OpenRepository("")
	repository.OpenRepository(dir)
	if err := repository.RequireOpened(); err == nil || err != repository.Err() {
		t.Fatalf("expected the repository discovery error, got %v", err)
	}
	if repository.GitDir() != "" || repository.WorkDir() != "" || repository.IsBare() || repository.Config() != nil {
		t.Fatal("unexpected repository state after discovery failed")
	}
	if code := ExitCode(checkCommitsCmd.Execute([]string{"HEAD"}, nil)); code != 2 {
		t.Fatalf("check-commits outside a repository: got %d, want 2", code)
	}
	if err := (versionCommand{}).Execute(nil); err != nil {
		t.Fatalf("version outside a repository: %v", err)
	}
	cmd := exec.Command("git", "init", dir)
	cmd.Env = gitTestEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	repository.OpenRepository(dir)
	if err := repository.RequireOpened(); err != nil || repository.WorkDir() == "" {
		t.Fatalf("repository discovery after git init: %v", err)
	}
}
