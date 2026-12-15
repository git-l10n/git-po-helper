package cmd

import (
	"os"
	"testing"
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
