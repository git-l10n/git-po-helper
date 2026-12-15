package cmd

import (
	"errors"

	"github.com/git-l10n/git-po-helper/util"
)

type checkFailure struct{ error }

func (e checkFailure) Unwrap() error { return e.error }

// checkResultError preserves the command's choice of diagnostic and usage.
func checkResultError(result util.CheckResult, diagnostic error) error {
	if result == util.CheckPassed {
		return nil
	}
	if diagnostic == nil {
		diagnostic = NewExitWithoutMessage()
	}
	if result == util.CheckFailed {
		return checkFailure{diagnostic}
	}
	return diagnostic
}

// ExitCode reserves 1 for confirmed findings. Unclassified errors fail closed.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var failure checkFailure
	if errors.As(err, &failure) {
		return 1
	}
	return 2
}
