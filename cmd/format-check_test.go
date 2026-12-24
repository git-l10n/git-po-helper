package cmd

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func TestProjectPolicyHelp(t *testing.T) {
	for _, cmd := range []*cobra.Command{checkPoCmd.Command(), checkCommitsCmd.Command()} {
		if cmd.Flags().Lookup("policy").DefValue != "auto" ||
			!strings.Contains(cmd.Example, cmd.Name()+" --policy=generic --pot-file=no") {
			t.Errorf("%s should show how to opt out of Git rules offline", cmd.Name())
		}
	}
}

func TestFormatFlag(t *testing.T) {
	t.Setenv("NO_GO_FORMAT_CHECK", "true")
	const option = "--no-go-format-check"
	for _, cmd := range []*cobra.Command{checkPoCmd.Command(), checkCommitsCmd.Command(), updateCmd.Command()} {
		if !strings.Contains(cmd.Long, "msgfmt") || !strings.Contains(cmd.Long, "format") {
			t.Fatalf("%s missing format check description", cmd.Name())
		}
		if !strings.Contains(cmd.Flags().FlagUsages(), option) {
			t.Fatalf("%s missing format option", cmd.Name())
		}
		for _, key := range []string{noGoFormatCheck, cmd.Name() + "--" + noGoFormatCheck} {
			old := viper.Get(key)
			t.Cleanup(func() { viper.Set(key, old) })
			viper.Set(key, true)
		}
		root := &cobra.Command{Use: cmd.Name(), SilenceErrors: true, SilenceUsage: true}
		registerFormatCheck(root)
		var got string
		root.RunE = func(c *cobra.Command, _ []string) error {
			got = strconv.FormatBool(checkInvocation(c).NoGoFormatCheck)
			return nil
		}
		check := func(want string, args ...string) {
			got = "help"
			root.SetArgs(append([]string{}, args...))
			if _, err := executeCommand(root); err != nil {
				got = "error"
			}
			if got != want {
				t.Fatalf("%s %v: got %s, want %s", cmd.Name(), args, got, want)
			}
		}
		root.PersistentPreRunE = func(*cobra.Command, []string) error { return errors.New("missing prerequisite") }
		check("error", option)
		root.PersistentPreRunE = nil
		check("false")
		check("true", option+"=true")
		check("false", option+"=false")
		check("true", option)
		check("false")
		check("help", option, "--help")
		check("false")
		check("error", option, option+"=invalid")
		check("false")
	}
}

func TestCommitReportFlagReset(t *testing.T) {
	c := new(checkCommitsCommand).Command()
	c.RunE = func(*cobra.Command, []string) error { return nil }
	c.SetArgs([]string{"--format=markdown", "--markdown-preview=preview.md", "--markdown-preview-limit=256"})
	if _, err := executeCommand(c); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"format", "markdown-preview", "markdown-preview-limit"} {
		f := c.Flags().Lookup(name)
		if f.Changed || f.Value.String() != f.DefValue {
			t.Errorf("retained %s", name)
		}
	}
}
