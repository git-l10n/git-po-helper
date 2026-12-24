package util

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssessGitPot(t *testing.T) {
	const docs = "core.ignoreCase, core.fileMode::\n"
	configs, err := parseConfigManpage("core.adoc", strings.NewReader(docs), false)
	if err != nil {
		t.Fatal(err)
	}
	const header = `msgid ""
msgstr "Project-Id-Version: Git VERSION\nLanguage: LANGUAGE\n"

`
	const body = `msgid "Ⱥ core.ignorecase, core.filemode"
msgid_plural "core.ignorecase"
msgstr[0] ""
msgstr[1] ""
`
	bad := strings.Replace(header, "Git", "Gitk", 1) + body
	check := func(data string, configs []string, err error, want CheckResult, projects, mismatches int) potAssessment {
		t.Helper()
		a := assessGitPot("po/git.pot", "HEAD", []byte(data), configs, err)
		if a.status() != want || len(a.project) != projects || len(a.mismatches) != mismatches {
			t.Fatalf("assessment = %+v, want %v, %d projects, %d mismatches", a, want, projects, mismatches)
		}
		return a
	}
	a := check(bad, configs, nil, CheckFailed, 1, 3)
	if a.project[0].rule != "header.project" || a.mismatches[2].Line != 5 || !strings.Contains(a.mismatches[2].Message, "(msgid_plural)") {
		t.Fatal(a)
	}
	if !errors.Is(check(bad, nil, os.ErrNotExist, CheckError, 1, 0).err, os.ErrNotExist) {
		t.Fatal("lost documentation error")
	}
	check(bad, nil, nil, CheckError, 1, 0)
	check(body, configs, nil, CheckFailed, 1, 3)
	reverse := "core.filemode then core.ignorecase"
	check(header+"msgid \""+reverse+"\"\nmsgstr \"\"\n", configs, nil, CheckFailed, 0, 2)
	if got := collectConfigMismatchErrs(reverse, configs, 4, "msgid"); len(got) != 1 {
		t.Fatalf("legacy POT behavior changed: %v", got)
	}
	check(header, configs, nil, CheckPassed, 0, 0)
	check(header+header, configs, nil, CheckFailed, 1, 0)
	check(header+"#~ msgid \"core.ignorecase\"\n#~ msgstr \"\"\n", configs, nil, CheckPassed, 0, 0)
}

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
