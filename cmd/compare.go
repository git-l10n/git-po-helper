package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
	"github.com/git-l10n/git-po-helper/util"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type compareCommand struct {
	cmd *cobra.Command
	O   struct {
		Range           string
		Commit          string
		Since           string
		Stat            bool
		AssertNoChanges bool
		AssertChanges   bool
		MsgIDOnly       bool
		Output          string
		NoHeader        bool
		JSON            bool
		WithContext     bool
		WithoutContext  bool
	}
}

func (v *compareCommand) Command() *cobra.Command {
	if v.cmd != nil {
		return v.cmd
	}

	v.cmd = &cobra.Command{
		Use:   "compare [-r range | --commit <commit> | --since <commit>] [[<src>] <target>]",
		Short: "Show changes between two l10n files",
		Long: `By default: output new or changed entries to stdout.
Use -o <file> to write to a file (avoids stderr mixing when redirecting stdout).
With --stat: show diff statistics between two l10n file versions.

With --msgid: only compare msgid; same msgid is considered unchanged
(ignore msgstr, fuzzy status changes).

Assert modes (for CI; mutually exclusive with --stat):
- --assert-no-changes: fail if there are new or changed entries; output goes to stderr on failure
- --assert-changes: fail if there are no new or changed entries

If no po/XX.po argument is given, the PO file is selected from changed files
(interactive when multiple, auto when single).

Modes:
- --commit <commit>: compare parent of commit with the specified commit
- --since <commit>: compare since commit with current working tree
- -r ..<commit>: compare the current working tree with the specified commit
- no --commit/--since: compare HEAD with current working tree (local changes)

Exactly one of --range, --commit and --since may be specified.
Ordinary comparison output is empty when there are no new or changed entries.

JSON output includes review context by default. Use --with-context
to select JSON output explicitly, including on stdout, and use
--without-context to omit the context. These flags are mutually exclusive.
JSON with context cannot be written to a .po file.
The standard review input path (` + util.DefaultReviewBase + util.ReviewInputJSONSuffix + `)
also selects JSON. Context is unavailable with --stat, --assert-*,
--msgid, and --no-header.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.Execute(args)
		},
	}
	v.cmd.Flags().BoolVar(&v.O.Stat, "stat", false, "show diff statistics (default: output new or changed entries)")
	v.cmd.Flags().BoolVar(&v.O.AssertNoChanges, "assert-no-changes", false, "fail (exit 1) if there are new or changed entries; output goes to stderr on failure")
	v.cmd.Flags().BoolVar(&v.O.AssertChanges, "assert-changes", false, "fail (exit 1) if there are no new or changed entries")
	v.cmd.Flags().BoolVar(&v.O.MsgIDOnly, "msgid", false, "only compare msgid; same msgid is unchanged (ignore msgstr, fuzzy)")
	v.cmd.Flags().StringVarP(&v.O.Range, "range", "r", "",
		"revision range: a..b (a and b), a.. (a and working tree), ..b (working tree and b), or a (a~ and a)")
	v.cmd.Flags().StringVar(&v.O.Commit, "commit", "",
		"equivalent to -r <commit>^..<commit>")
	v.cmd.Flags().StringVar(&v.O.Since, "since", "",
		"equivalent to -r <commit>.. (compare commit with working tree)")
	v.cmd.Flags().StringVarP(&v.O.Output, "output", "o", "",
		"write output to file (use - for stdout); empty output overwrites file")
	v.cmd.Flags().BoolVar(&v.O.NoHeader, "no-header", false, "omit header from output (empty header in PO)")
	v.cmd.Flags().BoolVar(&v.O.JSON, "json", false, "output JSON instead of PO when there are new or changed entries")
	v.cmd.Flags().BoolVar(&v.O.WithContext, "with-context", false, "output JSON with review context, even when there are no changes")
	v.cmd.Flags().BoolVar(&v.O.WithoutContext, "without-context", false, "omit review context from JSON output")

	_ = viper.BindPFlag("compare--range", v.cmd.Flags().Lookup("range"))
	_ = viper.BindPFlag("compare--commit", v.cmd.Flags().Lookup("commit"))
	_ = viper.BindPFlag("compare--since", v.cmd.Flags().Lookup("since"))
	_ = viper.BindPFlag("compare--output", v.cmd.Flags().Lookup("output"))

	return v.cmd
}

func (v compareCommand) Execute(args []string) error {
	if v.O.WithContext && v.O.WithoutContext {
		return NewErrorWithUsage("--with-context and --without-context are mutually exclusive")
	}

	// --assert-no-changes and --assert-changes are mutually exclusive with each other and with --stat
	if v.O.AssertNoChanges && v.O.AssertChanges {
		return NewErrorWithUsageF("--assert-no-changes and --assert-changes are mutually exclusive")
	}
	if v.O.Stat && (v.O.AssertNoChanges || v.O.AssertChanges) {
		return NewErrorWithUsageF("--stat cannot be used with --assert-no-changes or --assert-changes")
	}
	contextSupported := !v.O.Stat && !v.O.AssertNoChanges && !v.O.AssertChanges && !v.O.MsgIDOnly && !v.O.NoHeader
	if v.O.WithContext && !contextSupported {
		return NewErrorWithUsage("--with-context cannot be used with --stat, --assert-*, --msgid, or --no-header")
	}
	if contextSupported && !v.O.WithoutContext && (v.O.WithContext || v.O.JSON) &&
		strings.EqualFold(filepath.Ext(v.O.Output), ".po") {
		return NewErrorWithUsage("JSON with context cannot be written to a .po file")
	}

	target, err := util.ResolveRevisionsAndFiles(v.O.Range, v.O.Commit, v.O.Since, args)
	if err != nil {
		return NewStandardErrorF("%v", err)
	}
	if err := resolveCompareSourcePaths(target, len(args) == 0); err != nil {
		return NewStandardErrorF("%v", err)
	}
	if v.O.Stat {
		return v.executeStat(target.OldCommit, target.OldFile, target.NewCommit, target.NewFile)
	}
	if v.O.Output != "" && v.O.Output != "-" {
		v.O.Output, err = filepath.Abs(v.O.Output)
		if err != nil {
			return NewStandardErrorF("cannot resolve compare output: %v", err)
		}
	}
	var standardReviewOutput bool
	if filepath.IsAbs(v.O.Output) && contextSupported {
		defaultInput, err := filepath.Abs(util.DefaultReviewBase + util.ReviewInputJSONSuffix)
		if err != nil {
			return NewStandardErrorF("cannot resolve default review input: %v", err)
		}
		standardReviewOutput = v.O.Output == defaultInput
	}
	v.O.JSON = v.O.JSON || v.O.WithContext || standardReviewOutput
	if v.O.JSON && contextSupported && !v.O.WithoutContext {
		if standardReviewOutput {
			err = util.PrepareReviewInputWithContext(target, v.O.Output)
		} else {
			err = util.WriteCompareJSONWithContext(target, v.O.Output, v.O.WithContext)
		}
		if err != nil {
			return NewStandardErrorF("failed to prepare review input with context: %v", err)
		}
		return nil
	}
	return v.executeNew(target.OldCommit, target.OldFile, target.NewCommit, target.NewFile)
}

func resolveCompareSourcePaths(target *util.CompareTarget, autoSelected bool) error {
	// Git object paths in a bare repository have no corresponding worktree paths.
	if repository.Opened() && repository.IsBare() && target.OldCommit != "" && target.NewCommit != "" {
		return nil
	}
	var worktree, physicalWorktree string
	if autoSelected || target.OldCommit != "" || target.NewCommit != "" {
		worktree = repository.WorkDir()
		// On macOS the current directory can use /private/var while the
		// repository was opened through /var. Keep Git paths relative to
		// the spelling used by the repository.
		physicalWorktree, _ = filepath.EvalSymlinks(worktree)
	}
	for _, file := range []*string{&target.OldFile, &target.NewFile} {
		path := *file
		if autoSelected {
			// Git lists changed paths relative to the worktree root.
			path = filepath.Join(worktree, path)
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("cannot resolve compare source %q: %w", *file, err)
		}
		if physicalWorktree != "" && physicalWorktree != worktree {
			relative, err := filepath.Rel(physicalWorktree, absolute)
			if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				absolute = filepath.Join(worktree, relative)
			}
		}
		*file = absolute
	}
	return nil
}

func (v compareCommand) executeNew(oldCommit, oldFile, newCommit, newFile string) error {
	var printStdout bool
	outputDest := v.O.Output
	if outputDest == "" {
		outputDest = "-"
	}
	if outputDest == "-" {
		printStdout = true
	}
	// For assert mode, output to file so we can check if empty (use -o or fixed path)
	if v.O.AssertNoChanges || v.O.AssertChanges {
		if outputDest == "-" {
			outputDest = filepath.Join(os.TempDir(), "git-po-helper-compare-assert.po")
			defer os.Remove(outputDest)
		}
	}

	log.Debugf("outputting new entries from '%s:%s' to '%s:%s'",
		oldCommit, oldFile, newCommit, newFile)
	err := util.PrepareReviewData(oldCommit, oldFile, newCommit, newFile, outputDest, v.O.NoHeader, v.O.JSON, v.O.MsgIDOnly)
	if err != nil {
		return NewStandardErrorF("failed to prepare review data: %v", err)
	}

	if v.O.AssertNoChanges || v.O.AssertChanges {
		data, err := os.ReadFile(outputDest)
		if err != nil {
			return NewStandardErrorF("failed to read compare output: %v", err)
		}
		hasChanges := len(data) > 0
		if hasChanges && printStdout {
			if _, err := os.Stdout.Write(data); err != nil {
				return err
			}
		}
		if v.O.AssertNoChanges && hasChanges {
			return checkResultError(util.CheckFailed, NewStandardError("assert-no-changes failed: found new or changed entries"))
		}
		if v.O.AssertChanges && !hasChanges {
			return checkResultError(util.CheckFailed, NewStandardError("assert-changes failed: no new or changed entries"))
		}
	}
	return nil
}

func (v compareCommand) executeStat(oldCommit, oldFile, newCommit, newFile string) error {
	target := &util.CompareTarget{OldCommit: oldCommit, OldFile: oldFile, NewCommit: newCommit, NewFile: newFile}
	oldJ, newJ, err := util.LoadCompareCatalogs(target)
	if err != nil {
		return NewStandardErrorF("%v", err)
	}

	stat, _ := util.CompareGettextEntries(oldJ, newJ, v.O.MsgIDOnly)

	diffStat := ""
	if stat.Added != 0 {
		diffStat = fmt.Sprintf("%d new", stat.Added)
	}
	if stat.Changed != 0 {
		if diffStat != "" {
			diffStat += ", "
		}
		diffStat += fmt.Sprintf("%d changed", stat.Changed)
	}
	if stat.Deleted != 0 {
		if diffStat != "" {
			diffStat += ", "
		}
		diffStat += fmt.Sprintf("%d removed", stat.Deleted)
	}
	if diffStat != "" {
		_, err = fmt.Println(diffStat)
	} else {
		_, err = fmt.Fprintln(os.Stderr, "Nothing changed.")
	}
	return err
}

var compareCmd = compareCommand{}

func init() {
	rootCmd.AddCommand(compareCmd.Command())
}
