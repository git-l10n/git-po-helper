package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestUpdateFinalCheck(t *testing.T) {
	for _, tool := range []string{"msgmerge", "msgfmt"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	dir := t.TempDir()
	pot, po := filepath.Join(dir, "format.pot"), filepath.Join(dir, "en.po")
	old, wasSet := viper.Get("pot-file"), viper.IsSet("pot-file")
	flag := rootCmd.Command().PersistentFlags().Lookup("pot-file")
	value, changed := flag.Value.String(), flag.Changed
	defer func() {
		if err := flag.Value.Set(value); err != nil {
			t.Error(err)
		}
		flag.Changed = changed
		if viper.Get("pot-file") != old || viper.IsSet("pot-file") != wasSet {
			t.Error("pot-file state changed after cleanup")
		}
	}()
	if err := flag.Value.Set(pot); err != nil {
		t.Fatal(err)
	}
	flag.Changed = true

	// Use t0020-update.sh's format conflict plus a new entry so we can
	// observe the replacement even when the final validation fails.
	const original = `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"PO-Revision-Date: 2026-06-01 00:00+0000\n"
"Last-Translator: Tester <test@example.com>\n"
"Language-Team: English\n"
"Language: en\n"
"MIME-Version: 1.0\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"

#, c-format
msgid "value: %s"
msgstr "translated: %s"
`
	const added = `
msgid "new entry"
msgstr ""
`
	template := strings.Replace(original, "translated: %s", "", 1) + added
	if err := os.WriteFile(pot, []byte(template), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, input string, want int) {
		t.Helper()
		if err := os.WriteFile(po, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		err := updateCmd.Execute([]string{po})
		if got := ExitCode(err); got != want {
			t.Fatalf("update returned %d (%v), want %d", got, err, want)
		}
		data, err := os.ReadFile(po)
		if err != nil || !strings.Contains(string(data), `msgid "new entry"`) {
			t.Fatalf("expected merged catalog, got %q (%v)", data, err)
		}
	}
	run(t, strings.Replace(original, "translated: %s", "translated: %d", 1), 2)
	t.Run("tool failure", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, "msgfmt"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
		path := os.Getenv("PATH")
		defer os.Setenv("PATH", path)
		if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+path); err != nil {
			t.Fatal(err)
		}
		run(t, original, 2)
	})
	run(t, original, 0)
}
