package cmd

import (
	"github.com/git-l10n/git-po-helper/util"
	"github.com/spf13/cobra"
)

const noGoFormatCheck = "no-go-format-check"

func registerFormatCheck(cmd *cobra.Command) {
	cmd.Flags().Bool(noGoFormatCheck, false,
		"skip additional Go format and compatibility checks, keeping msgfmt and existing checks")
}

func checkInvocation(cmd *cobra.Command) *util.CheckInvocation {
	disabled, _ := cmd.Flags().GetBool(noGoFormatCheck)
	return &util.CheckInvocation{NoGoFormatCheck: disabled}
}

func registerReportFormat(cmd *cobra.Command) {
	cmd.Flags().String("format", "text", "main report format: text or markdown")
}

// Only CLI checks produce reports. Internal invocations keep an empty format.
func reportInvocation(cmd *cobra.Command) (*util.CheckInvocation, error) {
	format, _ := cmd.Flags().GetString("format")
	if format != "text" && format != "markdown" {
		return nil, NewErrorWithUsage("--format must be text or markdown")
	}
	inv := checkInvocation(cmd)
	inv.ReportFormat = format
	return inv, nil
}

// Clear retained flags even when Cobra exits before RunE.
func executeCommand(root *cobra.Command) (*cobra.Command, error) {
	cmd, err := root.ExecuteC()
	if cmd.Flags().Lookup(noGoFormatCheck) != nil {
		for _, name := range []string{noGoFormatCheck, "help", "policy", "format", "markdown-preview", "markdown-preview-limit"} {
			if f := cmd.Flags().Lookup(name); f != nil && f.Changed {
				_ = f.Value.Set(f.DefValue)
				f.Changed = false
			}
		}
	}
	return cmd, err
}
