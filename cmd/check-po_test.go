package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestCheckPoBatch(t *testing.T) {
	// Isolate catalog checks from the repository and template settings.
	policy := checkPoCmd.Command().Flags().Lookup("policy")
	t.Cleanup(func() { _ = policy.Value.Set(policy.DefValue) })
	_ = policy.Value.Set("generic")
	filter := checkPoCmd.Command().Flags().Lookup("no-check-filter")
	pot := rootCmd.Command().PersistentFlags().Lookup("pot-file")
	for flag, value := range map[string]string{"no-check-filter": "true", "pot-file": "no"} {
		f := filter
		if flag == "pot-file" {
			f = pot
		}
		old, changed := f.Value.String(), f.Changed
		t.Cleanup(func() {
			if err := f.Value.Set(old); err != nil {
				t.Error(err)
			}
			f.Changed = changed
		})
		if err := f.Value.Set(value); err != nil {
			t.Fatal(err)
		}
		f.Changed = true
	}

	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	const header = "msgid \"\"\nmsgstr \"\"\n\"Project-Id-Version: Sample\\n\"\n\"Content-Type: text/plain; charset=UTF-8\\n\"\n\n"
	good := write("en.po", header+"msgid \"hello\"\nmsgstr \"hi\"\n")
	bad := write("de.po", header+"msgid \"unfinished\"\n")
	template := write("sample.pot", header+"msgid \"hello\"\nmsgstr \"\"\n")
	missing := filepath.Join(dir, "missing.po")
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 2}, {[]string{t.TempDir()}, 2}, {[]string{write("invalid.txt", "")}, 2},
		{[]string{good}, 0}, {[]string{bad}, 1}, {[]string{dir}, 1},
		{[]string{bad, good}, 1}, {[]string{bad, good, template}, 2}, // Non-Git POT.
		{[]string{bad, missing}, 2}, {[]string{missing, bad}, 2},
	} {
		err := checkPoCmd.Execute(tc.args)
		if got := ExitCode(err); got != tc.want {
			t.Errorf("check-po %v returned %d (%v), want %d", tc.args, got, err, tc.want)
		}
	}
	root := rootCmd.Command()
	old := viper.Get("check-po--policy")
	t.Cleanup(func() { root.SetArgs(nil); viper.Set("check-po--policy", old) })
	viper.Set("check-po--policy", "generic")
	root.SetArgs([]string{"check-po", "--policy=generic", good})
	if _, err := executeCommand(root); err != nil {
		t.Fatal(err)
	}
	root.SetArgs([]string{"check-po", good})
	if _, err := executeCommand(root); ExitCode(err) != 1 {
		t.Fatalf("default must reject the Sample header after generic: %v", err)
	}
}
