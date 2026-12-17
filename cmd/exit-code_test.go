package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/git-l10n/git-po-helper/util"
)

func TestOfflineCommandErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.po")
	root := rootCmd.Command()
	if !root.SilenceErrors || !root.SilenceUsage {
		t.Fatal("Cobra must leave diagnostics and usage to main")
	}
	for _, tc := range []struct {
		name  string
		args  []string
		usage bool
	}{
		{"msg-cat", nil, true},
		{"msg-cat", []string{missing}, false},
		{"msg-select", nil, true},
		{"msg-select", []string{missing}, false},
		{"agent-run", []string{"unknown-action"}, true},
		{"agent-test", []string{"unknown-action"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd, _, err := root.Find([]string{tc.name})
			if err != nil || cmd == root || cmd.RunE == nil {
				t.Fatalf("cannot resolve %s: %v", tc.name, err)
			}
			// Exercise the registered handler without starting an agent.
			err = cmd.RunE(cmd, tc.args)
			if ExitCode(err) != 2 || IsErrorWithUsage(err) != tc.usage ||
				IsExitWithoutMessage(err) || err.Error() == "" {
				t.Errorf("args %v: expected execution failure with usage=%t, got %v", tc.args, tc.usage, err)
			}
		})
	}
}

func TestExitCode(t *testing.T) {
	pass, fail, fault := util.CheckPassed, util.CheckFailed, util.CheckError
	for _, tc := range []struct {
		result util.CheckResult
		want   int
	}{
		{pass, 0},
		{pass.Merge(fail), 1},
		{fail.Merge(pass), 1},
		{fault, 2},
		{fail.Merge(fault), 2},
		{fault.Merge(fail), 2},
		{fault.Merge(pass), 2},
	} {
		err := checkResultError(tc.result, errors.New("diagnostic"))
		if err != nil {
			err = fmt.Errorf("context: %w", err)
		}
		if got := ExitCode(err); got != tc.want {
			t.Errorf("ExitCode(%v) = %d, want %d", tc.result, got, tc.want)
		}
	}
	if ExitCode(errors.New("unknown")) != 2 {
		t.Error("unclassified error must be an execution failure")
	}
}

func TestCheckDiagnosticPolicy(t *testing.T) {
	silent := checkResultError(util.CheckFailed, NewExitWithoutMessage())
	if !IsExitWithoutMessage(silent) || IsErrorWithUsage(silent) || ExitCode(silent) != 1 {
		t.Error("silent finding lost its classification or output policy")
	}
	usage := fmt.Errorf("args: %w", NewErrorWithUsage("missing argument"))
	if !IsErrorWithUsage(usage) || IsExitWithoutMessage(usage) || ExitCode(usage) != 2 {
		t.Error("wrapped usage error lost its classification or output policy")
	}
}
