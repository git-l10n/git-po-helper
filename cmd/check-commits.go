package cmd

import (
	"github.com/git-l10n/git-po-helper/util"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type checkCommitsCommand struct {
	cmd *cobra.Command
}

func (v *checkCommitsCommand) Command() *cobra.Command {
	if v.cmd != nil {
		return v.cmd
	}

	v.cmd = &cobra.Command{
		Use:   "check-commits [<range>]",
		Short: "Check commits for l10n conventions",
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.Execute(args)
		},
	}
	v.cmd.Flags().Bool("no-gpg",
		false,
		"do no verify gpg-signed commit")
	v.cmd.Flags().String("commit-window", "30d",
		"rolling author-date window per author and PO file (d = days, m = 30 days); warn at 2 commits, fail at 3")
	_ = viper.BindPFlag("check-commits--commit-window", v.cmd.Flags().Lookup("commit-window"))
	v.cmd.Flags().Bool("no-use-mailmap", false,
		"use original identities when comparing authors and committers and grouping translations")
	v.cmd.Flags().BoolP("force",
		"f",
		false,
		"skip confirmation and check at most MAX_COMMITS commits")
	v.cmd.Flags().String("report-typos",
		"",
		"way to display typos (none, warn, error)")
	v.cmd.Flags().Bool("check-initial-letter-case", false,
		"check initial ASCII letter case in translations")
	v.cmd.Flags().String("report-file-locations",
		"",
		"report location violations: error (default, can fail), warn (continue), none (info, continue)")
	v.cmd.Flags().Bool("no-check-filter",
		false,
		"skip Git filter attribute and PO location comment checks")
	_ = viper.BindPFlag("check-commits--no-gpg", v.cmd.Flags().Lookup("no-gpg"))
	_ = viper.BindPFlag("check-commits--no-use-mailmap", v.cmd.Flags().Lookup("no-use-mailmap"))
	_ = viper.BindPFlag("check-commits--force", v.cmd.Flags().Lookup("force"))
	_ = viper.BindPFlag("check-commits--report-typos", v.cmd.Flags().Lookup("report-typos"))
	_ = viper.BindPFlag("check-commits--check-initial-letter-case", v.cmd.Flags().Lookup("check-initial-letter-case"))
	_ = viper.BindPFlag("check-commits--report-file-locations", v.cmd.Flags().Lookup("report-file-locations"))
	_ = viper.BindPFlag("check-commits--no-check-filter", v.cmd.Flags().Lookup("no-check-filter"))
	return v.cmd
}

func (v checkCommitsCommand) Execute(args []string) error {
	return checkResultError(util.CmdCheckCommits(args...), NewStandardError("check-commits command failed"))
}

var checkCommitsCmd = checkCommitsCommand{}

func init() {
	rootCmd.AddCommand(checkCommitsCmd.Command())
}
