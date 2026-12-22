package cmd

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type updateCommand struct {
	cmd *cobra.Command
}

func (v *updateCommand) Command() *cobra.Command {
	if v.cmd != nil {
		return v.cmd
	}

	v.cmd = &cobra.Command{
		Use:   "update <XX.po>...",
		Short: "Update XX.po file",
		Long:  "Merge each PO and validate it with msgfmt and Go format checks.\nStop at the first failure (exit 2). Files already replaced stay updated.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.Execute(args)
		},
	}
	registerFormatCheck(v.cmd)
	v.cmd.Flags().Bool("no-location",
		false,
		"no filename and location in comment for entry")
	v.cmd.Flags().Bool("no-line-number",
		false,
		"no line number in comment for entry")
	_ = viper.BindPFlag("no-location", v.cmd.Flags().Lookup("no-location"))
	_ = viper.BindPFlag("no-line-number", v.cmd.Flags().Lookup("no-line-number"))
	return v.cmd
}

func (v updateCommand) Execute(args []string) error {
	if len(args) == 0 {
		return NewErrorWithUsage("no argument for update command")
	}
	if !checkInvocation(v.cmd).Update(args...) {
		return NewStandardError("update command failed")
	}
	return nil
}

var updateCmd = updateCommand{}

func init() {
	rootCmd.AddCommand(updateCmd.Command())
}
