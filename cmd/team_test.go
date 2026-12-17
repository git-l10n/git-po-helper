package cmd

import (
	"os"
	"testing"

	"github.com/git-l10n/git-po-helper/util/utiltest"
)

func TestTeamResult(t *testing.T) {
	utiltest.Chdir(t, t.TempDir())
	if err := os.Mkdir("po", 0755); err != nil {
		t.Fatal(err)
	}
	check := teamCmd.Command().Flags().Lookup("check")
	old, changed := check.Value.String(), check.Changed
	defer func() {
		_ = check.Value.Set(old)
		check.Changed = changed
	}()
	assertCodes := func(query, validate int) {
		t.Helper()
		for value, want := range map[string]int{"false": query, "true": validate} {
			if err := teamCmd.Command().Flags().Set("check", value); err != nil {
				t.Fatal(err)
			}
			if got := ExitCode(teamCmd.Execute(nil)); got != want {
				t.Errorf("team --check=%s got %d, want %d", value, got, want)
			}
		}
	}
	const path = "po/TEAMS"
	assertCodes(2, 2) // open failure
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatal(err)
	}
	assertCodes(2, 2) // read failure
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("Language: en\n"), 0644); err != nil {
		t.Fatal(err)
	}
	assertCodes(2, 1)
	if err := os.WriteFile(path, []byte("Language:\ten"), 0644); err != nil {
		t.Fatal(err)
	}
	assertCodes(0, 0)
}
