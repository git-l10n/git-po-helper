package cmd

import (
	"errors"
	"fmt"
	"testing"

	"github.com/git-l10n/git-po-helper/util"
)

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
