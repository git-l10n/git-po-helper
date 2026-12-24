package cmd

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/git-l10n/git-po-helper/util"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type checkPoCommand struct {
	cmd *cobra.Command
}

func (v *checkPoCommand) Command() *cobra.Command {
	if v.cmd != nil {
		return v.cmd
	}

	v.cmd = &cobra.Command{
		Use:   "check-po <XX.po|git.pot|directory>...",
		Short: "Check Git translations and standalone POT files",
		Long: "Check Git PO headers, formats and Unicode controls alongside msgfmt. A fixed POT path enables full Git template checks.\n" +
			"Pass --policy=generic for other projects. Direct Git POT inputs need Documentation/config.\n\n" +
			"Text and Markdown reports go to stdout. Usage and execution errors go to stderr.\n" +
			"Pattern findings give the msgid line and plural index when known.\n" +
			"Statistics count active PO entries once.\n" +
			"Core coverage compares the original PO with git-core.pot.\n" +
			"PASSED and PASSED WITH WARNINGS exit 0, FAILED exits 1, INCOMPLETE exits 2.\n" +
			"Use -v for individual checks or -q to omit tables and the result.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.Execute(args)
		},
	}
	registerFormatCheck(v.cmd)
	registerReportFormat(v.cmd)
	v.cmd.Flags().String("policy", "auto",
		"project rules: auto (Git with local template settings), generic (use each PO's project) or git-l10n (Git with a fixed --pot-file=<path> and PO inputs only)")
	v.cmd.Example = `  git po-helper check-po --pot-file=no po/fr.po
  git po-helper check-po --format=markdown --pot-file=no po/ >report.md
  git po-helper check-po --policy=generic --pot-file=no gitk/po/fr.po
  git po-helper check-po --policy=git-l10n --pot-file=po/git.pot po/fr.po
  git po-helper check-po po/git.pot`
	v.cmd.Flags().Bool("core",
		false,
		"also check XX.po against "+util.CorePot)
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
	_ = viper.BindPFlag("check-po--core", v.cmd.Flags().Lookup("core"))
	_ = viper.BindPFlag("check-po--report-typos", v.cmd.Flags().Lookup("report-typos"))
	_ = viper.BindPFlag("check-po--check-initial-letter-case", v.cmd.Flags().Lookup("check-initial-letter-case"))
	_ = viper.BindPFlag("check-po--report-file-locations", v.cmd.Flags().Lookup("report-file-locations"))
	_ = viper.BindPFlag("check-po--no-check-filter", v.cmd.Flags().Lookup("no-check-filter"))

	return v.cmd
}

func (v checkPoCommand) Execute(args []string) error {
	policy, _ := v.cmd.Flags().GetString("policy")
	inv, err := reportInvocation(v.cmd)
	if err != nil {
		return err
	}
	// Let the report writer diagnose a closed stdout pipe.
	pipes := make(chan os.Signal, 1)
	signal.Notify(pipes, syscall.SIGPIPE)
	defer signal.Stop(pipes)
	result := inv.CheckPo(policy, explicitPotOption(v.cmd), args...)
	if inv.SummaryShown || result == util.CheckFailed {
		return checkResultError(result, nil)
	}
	return checkResultError(result, NewStandardError("check-po command failed"))
}

var checkPoCmd = checkPoCommand{}

func init() {
	rootCmd.AddCommand(checkPoCmd.Command())
}
