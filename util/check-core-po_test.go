package util

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/git-l10n/git-po-helper/util/utiltest"
)

func TestCorePoResult(t *testing.T) {
	dir := t.TempDir()
	utiltest.Chdir(t, dir)
	if err := os.Mkdir(PoDir, 0700); err != nil {
		t.Fatal(err)
	}
	old, set := os.LookupEnv("TMPDIR")
	if err := os.Setenv("TMPDIR", dir); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if set {
			os.Setenv("TMPDIR", old)
		} else {
			os.Unsetenv("TMPDIR")
		}
	}()

	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path string, want CheckResult) {
		t.Helper()
		if got := CheckCorePoFile("en", path); got != want {
			t.Fatalf("Core PO result %v, want %v", got, want)
		}
		if files, err := filepath.Glob("tmp-core-po*"); err != nil || len(files) != 0 {
			t.Fatalf("leftover core PO files: %v, %v", files, err)
		}
	}

	const entry = "#, c-format\nmsgid \"value: %s\"\nmsgstr "
	const target = ".PHONY: po/git-core.pot\npo/git-core.pot:\n\t"
	template := filepath.Join(PoDir, CorePot)
	write("en.po", potCheckPOHeader(entry+"\"value: %s\"\n"))
	write(template, potCheckPOHeader(entry+"\"\"\n"))
	write("Makefile", target+"false\n")
	check("en.po", CheckError)
	write("Makefile", target+"true\n")
	check("en.po", CheckPassed)
	check(".", CheckError) // reading a directory fails during the copy
	check("en.po", CheckPassed)
	write(template, "invalid declaration\n")
	check("en.po", CheckError) // msgmerge rejects the template
	write(template, potCheckPOHeader(entry+"\"\"\n"))
	check("en.po", CheckPassed)
	write("en.po", potCheckPOHeader(entry+"\"value: %d\"\n"))
	check("en.po", CheckFailed)
}
