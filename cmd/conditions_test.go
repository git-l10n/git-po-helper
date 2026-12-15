package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionConditionExitCode(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"--ge", "0"}, 0},
		{[]string{"--lt", "0"}, 1},
		{[]string{"--eq", "bad"}, 2},
		{[]string{"--ge", "0", "--lt", "1"}, 2},
	} {
		var v versionCommand
		if err := v.Command().ParseFlags(tc.args); err != nil {
			t.Fatal(err)
		}
		err := v.Execute(nil)
		if ExitCode(err) != tc.code || IsExitWithoutMessage(err) != (tc.code == 1) {
			t.Errorf("version %v: got %d (%v), want %d with only mismatch silent", tc.args, ExitCode(err), err, tc.code)
		}
	}
}

func TestCompareConditionExitCode(t *testing.T) {
	dir := t.TempDir()
	old, changed := filepath.Join(dir, "old.po"), filepath.Join(dir, "new.po")
	for file, translation := range map[string]string{old: "before", changed: "after"} {
		if err := os.WriteFile(file, []byte("msgid \"value\"\nmsgstr \""+translation+"\"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		target             string
		changes, noChanges bool
		code               int
	}{
		{changed, false, false, 0},
		{changed, true, false, 0},
		{old, false, true, 0},
		{old, true, false, 1},
		{changed, false, true, 1},
		{old, true, true, 2},
		{filepath.Join(dir, "missing.po"), true, false, 2},
	} {
		var v compareCommand
		v.O.AssertChanges, v.O.AssertNoChanges = tc.changes, tc.noChanges
		v.O.Output = filepath.Join(dir, "out.po")
		err := v.Execute([]string{old, tc.target})
		if got := ExitCode(err); got != tc.code {
			t.Errorf("%+v: got %d (%v)", tc, got, err)
		} else if got == 1 && (IsExitWithoutMessage(err) || !strings.HasPrefix(err.Error(), "assert-")) {
			t.Errorf("missing assertion diagnostic: %v", err)
		}
	}
}
