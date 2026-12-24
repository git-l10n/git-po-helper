package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/util/utiltest"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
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

func TestCoreFormatStages(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	for key, value := range map[string]any{"check-po--core": true, "pot-file": "no", "check--no-check-filter": true} {
		defer viper.Set(key, viper.Get(key))
		viper.Set(key, value)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("TMPDIR", dir)
	if err := os.Mkdir(PoDir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("REAL_PATH", os.Getenv("PATH"))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	write("msgfmt", `#!/bin/sh
for file do :; done
stage=full
case "$file" in *tmp-core-po*) stage=core ;; esac
if test "$stage" = core && test -n "$FAIL_CORE"
then
    rc=$FAIL_CORE
    if test "$rc" = 1; then echo "msgfmt: found 1 fatal error" >&2; fi
else
    PATH="$REAL_PATH" msgfmt "$@"
    rc=$?
fi
echo "$stage $rc" >>calls
exit "$rc"
`)
	write("Makefile", "po/git-core.pot:\n\ttrue\n")
	write(filepath.Join(PoDir, CorePot), potCheckPOHeader("msgid \"keep\"\nmsgstr \"\"\n"))
	const body = "msgid \"keep\"\nmsgstr \"kept\"\n\n#, c-format\nmsgid \"other %s\"\nmsgstr \"other %s\"\n"
	for _, tc := range []struct {
		disabled, badFull, badCopy bool
		failCore, native           string
		want                       CheckResult
	}{
		{true, false, true, "", "full 0\ncore 0\n", CheckPassed},
		{true, true, false, "", "full 1\ncore 0\n", CheckFailed},
		{false, true, false, "", "full 1\ncore 0\n", CheckFailed},
		{false, false, true, "", "full 0\ncore 0\n", CheckFailed},
		{false, false, false, "1", "full 0\ncore 1\n", CheckFailed},
		{false, true, false, "2", "full 1\ncore 2\n", CheckError},
		{false, false, false, "", "full 0\ncore 0\n", CheckPassed},
	} {
		data := potCheckPOHeader(body)
		if tc.badFull {
			data = strings.Replace(data, "msgstr \"other %s", "msgstr \"other %d", 1)
		}
		write("en.po", data)
		write("calls", "")
		t.Setenv("FAIL_CORE", tc.failCore)
		calls := 0
		rule := func(locale string, _ *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
			calls++
			if locale != "en" || len(entries) != 3 || entries[2].Obsolete != (calls == 2) {
				t.Fatalf("unexpected stage %d: %+v", calls, entries)
			}
			if calls == 2 && tc.badCopy {
				out.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: entries[1].Path, FirstLine: entries[1].FirstLine, Rule: "format.copy"}, Level: log.ErrorLevel})
			}
		}
		inv := &CheckInvocation{NoGoFormatCheck: tc.disabled, formatRules: []poFormatRule{rule}}
		var got CheckResult
		output := adviceOutput(t, func() { got = inv.CheckPo("generic", "", "en.po") })
		assertPoFiles(t, inv, poFileResult{path: "en.po", result: tc.want})
		native, err := os.ReadFile("calls")
		wantCalls := 2
		if tc.disabled {
			wantCalls = 0
		}
		if err != nil || string(native) != tc.native || calls != wantCalls || got != tc.want || strings.Contains(output, "format.copy") != (tc.badCopy && !tc.disabled) || !strings.Contains(output, "[en.po] (core)") {
			t.Fatalf("%+v: native %q (%v), Go %d, result %d\n%s", tc, native, err, calls, got, output)
		}
		for line := range strings.Lines(output) {
			if strings.Contains(line, "format.copy") && (!strings.Contains(line, "[en.po:") || !strings.Contains(line, "] (core)")) {
				t.Fatalf("missing core prompt on Go finding: %s", line)
			}
		}
		if b, err := os.ReadFile("en.po"); err != nil || string(b) != data {
			t.Fatalf("changed input: %v", err)
		}
		if files, err := filepath.Glob("tmp-core-po*"); err != nil || len(files) != 0 {
			t.Fatalf("leftovers: %v %v", files, err)
		}
	}
}
