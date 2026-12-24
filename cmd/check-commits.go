package cmd

import (
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/git-l10n/git-po-helper/util"
	log "github.com/sirupsen/logrus"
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
		Use:   "check-commits [--] [<revision> ...] [-- <path> ...]",
		Short: "Check commits for l10n conventions",
		Long: "Check commits for l10n conventions. The range defaults to HEAD@{u}..HEAD.\n" +
			"Use a leading -- to pass options to git rev-list and a second -- before paths.\n" +
			"With only a leading --, the first argument determines whether all arguments\n" +
			"are revisions or paths. Existing paths take precedence over revisions.\n" +
			"Paths select commits. Each selected commit is checked in full.\n" +
			"PO format checks supplement msgfmt in history and at the final revision.\n" +
			"Git header rules apply locally, on push and on PRs. Pass --policy=generic for other projects.\n" +
			"PRs use a trusted comparison template. --pot-file=no still checks changed Git POT files.\n" +
			"The full report goes to stdout. Usage and execution errors go to stderr.\n" +
			"The Markdown preview keeps whole sections and the result within the limit.\n" +
			"Quiet modes omit the result and preview content.",
		Example: `  git po-helper check-commits main..HEAD
  git po-helper check-commits --format=markdown main..HEAD >report.md
  git po-helper check-commits --markdown-preview=preview.md --markdown-preview-limit=30000 main..HEAD
  git po-helper check-commits -- -1 HEAD
  git po-helper check-commits -- --all -- po/fr.po
  git po-helper check-commits upstream..HEAD -- po/
  git po-helper check-commits -- po/fr.po
  git po-helper check-commits --pot-file=no -- -1 HEAD
  git po-helper check-commits --policy=generic --pot-file=no -- -1 HEAD`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.Execute(splitCommitArgs(args, cmd.ArgsLenAtDash()))
		},
	}
	registerFormatCheck(v.cmd)
	v.cmd.Flags().String("format", "text", "main report format: text or markdown")
	v.cmd.Flags().String("markdown-preview", "", "write a separate Markdown preview to a file")
	v.cmd.Flags().Int("markdown-preview-limit", util.MaxPreviewLimit, "maximum Unicode characters in the preview (128 to 60000)")
	v.cmd.Flags().String("policy", "auto",
		"project rules: auto (Git with trusted POT on pull requests) or generic (use each PO's project)")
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
		"skip confirmation and truncate at MAX_COMMITS (complete two-dot ranges always fail above the limit)")
	v.cmd.Flags().String("report-typos",
		"",
		"way to display typos (none, warn, error)")
	v.cmd.Flags().Bool("check-initial-letter-case", false,
		"check initial ASCII letter case in translations")
	v.cmd.Flags().String("report-file-locations",
		"",
		"report location violations as error (default), warn or none")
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

// Cobra removes the first -- but leaves any subsequent -- in args.
func splitCommitArgs(args []string, dash int) (revisions, paths []string) {
	if dash < 0 {
		return args, nil
	}
	if dash > 0 {
		return args[:dash], args[dash:]
	}
	for i, arg := range args {
		if arg == "--" {
			return args[:i], args[i+1:]
		}
	}
	if len(args) > 0 && isCommitPath(args[0]) {
		return nil, args
	}
	return args, nil
}

func isCommitPath(arg string) bool {
	if strings.HasPrefix(arg, "-") {
		return false
	}
	if _, err := os.Lstat(arg); err == nil {
		return true
	}
	// Plain names default to revisions. Only probe Git when a path-like
	// spelling could also be a revision or range, e.g. origin/main..HEAD.
	if !strings.ContainsAny(arg, "/*?[") && !strings.HasSuffix(arg, ".po") && !strings.HasPrefix(arg, ":") {
		return false
	}
	// --revs-only can succeed with empty output for an unknown revision.
	out, err := exec.Command("git", "rev-parse", "--revs-only", arg).Output()
	return err != nil || len(out) == 0
}

// On macOS stat of a /dev/fd alias and fstat of its descriptor can
// report different devices. Compare both identities, including symlinks.
func sameReportStream(dest os.FileInfo, stream *os.File, alias string) bool {
	if info, err := stream.Stat(); err == nil && os.SameFile(dest, info) {
		return true
	}
	info, err := os.Stat(alias)
	return err == nil && os.SameFile(dest, info)
}

func (v checkCommitsCommand) Execute(revisions, paths []string) error {
	policy, _ := v.cmd.Flags().GetString("policy")
	inv := checkInvocation(v.cmd)
	format, _ := v.cmd.Flags().GetString("format")
	if format != "text" && format != "markdown" {
		return NewErrorWithUsage("--format must be text or markdown")
	}
	inv.ReportFormat = format
	path, _ := v.cmd.Flags().GetString("markdown-preview")
	limit, _ := v.cmd.Flags().GetInt("markdown-preview-limit")
	if v.cmd.Flags().Changed("markdown-preview-limit") && !v.cmd.Flags().Changed("markdown-preview") {
		return NewErrorWithUsage("--markdown-preview-limit requires --markdown-preview")
	}
	if limit < util.MinPreviewLimit || limit > util.MaxPreviewLimit {
		return NewErrorWithUsageF("--markdown-preview-limit must be between %d and %d", util.MinPreviewLimit, util.MaxPreviewLimit)
	}
	if v.cmd.Flags().Changed("markdown-preview") {
		if path == "" {
			return NewErrorWithUsage("--markdown-preview requires a file name")
		}
		if dest, err := os.Stat(path); err == nil {
			if sameReportStream(dest, os.Stdout, "/dev/fd/1") {
				return NewStandardError("--markdown-preview must be separate from stdout")
			}
			if sameReportStream(dest, os.Stderr, "/dev/fd/2") {
				return NewStandardError("--markdown-preview must be separate from stderr")
			}
		}
		inv.MarkdownPreview = &util.MarkdownPreview{Path: path, Limit: limit}
	}
	// Let a closed consumer return EPIPE so we can finish the preview.
	pipes := make(chan os.Signal, 1)
	signal.Notify(pipes, syscall.SIGPIPE)
	defer signal.Stop(pipes)
	inv.PreflightError = checkPrerequisites(v.cmd)
	result := inv.CheckCommitsWithPolicy(policy, revisions, paths, explicitPotOption(v.cmd))
	if inv.PreflightError != nil || result == util.CheckFailed || log.IsLevelEnabled(log.InfoLevel) {
		return checkResultError(result, nil)
	}
	return checkResultError(result, NewStandardError("check-commits command failed"))
}

var checkCommitsCmd = checkCommitsCommand{}

func init() {
	rootCmd.AddCommand(checkCommitsCmd.Command())
}
