package util

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckGitPotFileResult(t *testing.T) {
	root := t.TempDir()
	pot := filepath.Join(root, "po", "git.pot")
	doc := filepath.Join(root, "Documentation", "config", "core.adoc")
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want CheckResult) {
		t.Helper()
		got, err := CheckGitPotFile(pot)
		if got != want || (err == nil) != (want == CheckPassed) {
			t.Fatalf("CheckGitPotFile = %v, %v, want %v", got, err, want)
		}
	}
	check(CheckError)
	write(pot, potCheckPOHeader("msgid \"core.ignorecase\"\nmsgstr \"\"\n"))
	check(CheckError)
	const config = "core.ignoreCase::\n"
	write(doc, config+strings.Repeat("x", bufio.MaxScanTokenSize))
	check(CheckError)
	write(doc, config)
	check(CheckFailed)
	valid := potCheckPOHeader("msgid \"core.ignoreCase\"\nmsgstr \"\"\n")
	write(pot, valid+"not-a-declaration\n")
	check(CheckError)
	write(pot, valid)
	check(CheckPassed)
}
