package util

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/flag"
	"github.com/git-l10n/git-po-helper/repository"
	"github.com/mattn/go-isatty"
	log "github.com/sirupsen/logrus"
)

func logRevListError(err error, stderr []byte) {
	msg := strings.TrimSpace(string(stderr))
	if msg != "" {
		log.Errorf("fail to run git-rev-list: %s\n%s", err, msg)
		return
	}
	log.Errorf("fail to run git-rev-list: %s", err)
}

const (
	defaultMaxCommits     = 100
	subjectWidthHardLimit = 72
	bodyWidthHardLimit    = 72
	commitSubjectPrefix   = "l10n:"
	l10nWorkflow          = ".github/workflows/l10n.yml"
	sobPrefix             = "Signed-off-by:"
	defaultEncoding       = "utf-8"
)

func getCommitChanges(commit string) ([]string, map[string]bool, bool) {
	var changes []string

	// Notes:
	// - for one commit's diff-tree: If there is only one <tree-ish> given,
	//   the commit is compared with its parents
	// - original: --diff-filter=ACM: only show added, copied, and modified files
	//   remove this filter to see all changes
	cmd := exec.Command("git",
		"diff-tree",
		"-r",
		"-z",
		"--no-renames",
		"--name-status",
		commit)
	buffer, err := cmd.Output()
	if err != nil {
		log.Errorf("commit %s: fail to run git-diff-tree: %s", AbbrevCommit(commit), err)
		return nil, nil, false
	}
	// With rename detection disabled, each status has exactly one path.
	// Deleted catalogs count toward the window but have no content to check.
	var deleted map[string]bool
	fields := strings.Split(string(buffer), "\x00")
	for i := 1; i+1 < len(fields); i += 2 {
		file := fields[i+1]
		changes = append(changes, file)
		if fields[i] == "D" && strings.HasSuffix(file, ".po") {
			if deleted == nil {
				deleted = make(map[string]bool)
			}
			deleted[file] = true
		}
	}
	if len(buffer) == 0 {
		// The default diff omits merge and root commits. Check TEAMS in
		// those commits without changing how other files are selected.
		out, err := exec.Command("git", "diff-tree", "--root", "-m", "--first-parent", "-r",
			"--no-commit-id", "--name-only", "--diff-filter=AMT", commit, "--", "po/TEAMS").Output()
		if err != nil {
			log.Errorf("commit %s: fail to check changes to po/TEAMS: %s", AbbrevCommit(commit), err)
			return nil, nil, false
		}
		if len(out) > 0 {
			changes = append(changes, "po/TEAMS")
		}
	}
	return changes, deleted, true
}

// Stop in CI only when no PO or TEAMS changes remain to check.
func checkCommitNotL10nChanges(outside, l10n []string) (result CheckResult, stop bool) {
	if len(outside) == 0 {
		return CheckPassed, false
	}
	event := flag.GitHubActionEvent()
	stop = len(l10n) == 0 && event != ""
	if stop && event == "push" {
		return CheckPassed, true
	}
	return CheckFailed, stop
}

func reportOutsidePaths(commit string, outside []string, result CheckResult, stop, more bool) {
	level := log.ErrorLevel
	if result == CheckPassed {
		level = log.WarnLevel
	}
	files := []string{""}
	for _, path := range outside {
		// Keep literal escapes distinct from controls escaped by diagnosticLine.
		if strings.ContainsAny(path, "\\\"") || !utf8.ValidString(path) {
			path = strconv.Quote(path)
		}
		files = append(files, "- "+path)
	}
	finding := diagnostic{
		Message: fmt.Sprintf("commit %s: found changes beyond the allowed localization paths", AbbrevCommit(commit)),
		Details: []diagnosticDetail{
			{"Files", files},
			{"Allowed paths", []string{PoDir + "/ and " + l10nWorkflow}},
			{"Reason", []string{"Localization changes are reviewed separately from unrelated changes."}},
			{"Fix", []string{"Move unrelated changes to a separate contribution."}},
		},
	}
	if stop {
		impact := "Checking stopped at this commit."
		if more {
			impact += " Remaining commits were not checked."
		}
		finding.Details = append(finding.Details, diagnosticDetail{"Impact", []string{impact}})
	}
	reportDiagnostics("Changes outside po/", level, reportFiltered, "", []diagnostic{finding})
}

// Collect per-commit diagnostics by origin. The PO checker prints its own.
type commitFileDiagnostics struct {
	teams  []diagnostic
	access []string
}

func (d *commitFileDiagnostics) checkCommitL10nFile(commit, fileName string) CheckResult {
	tmpFile := &FileRevision{
		Revision: commit,
		File:     fileName,
	}
	defer tmpFile.Cleanup()
	filePath, err := tmpFile.GetFile()
	if err != nil || filePath == "" {
		d.access = append(d.access, fmt.Sprintf("commit %s: fail to checkout %s of revision %s: %v",
			AbbrevCommit(commit), tmpFile.File, tmpFile.Revision, err))
		return CheckError
	}

	if fileName == "po/TEAMS" {
		return d.checkCommitTeams(commit, fileName, filePath)
	}
	locale := strings.TrimSuffix(filepath.Base(fileName), ".po")
	prompt := fmt.Sprintf("[%s@%s]",
		locale+".po",
		AbbrevCommit(commit))
	// Do not compare with POT template for tmpFile, because:
	// 1. we only know path of tmpfile, not the real PO file, fail to build POT,
	// 2. the temporary PO file is translated based on a history POT template.
	return CheckPoFileWithPrompt(locale, false, prompt, tmpFile)
}

func (d *commitFileDiagnostics) checkCommitTeams(commit, fileName, filePath string) CheckResult {
	teams, syntax, readErr := parseTeams(filePath, true)
	var findings []diagnostic
	for _, err := range syntax {
		findings = append(findings, diagnostic{Message: err.Error()})
	}
	existing, parentErr := previousTeamLanguages(commit, fileName)
	if readErr != nil {
		d.access = append(d.access, fmt.Sprintf("commit %s: fail to read %s: %v", AbbrevCommit(commit), fileName, readErr))
	}
	if parentErr != nil {
		d.access = append(d.access, fmt.Sprintf("commit %s: fail to read %s from first parent: %v", AbbrevCommit(commit), fileName, parentErr))
	} else if readErr == nil {
		findings = append(findings, checkNewTeams(teams, existing)...)
	}
	for _, finding := range findings {
		finding.Message = fmt.Sprintf("commit %s: %s", AbbrevCommit(commit), finding.Message)
		d.teams = append(d.teams, finding)
	}
	if readErr != nil || parentErr != nil {
		return CheckError
	}
	if len(findings) > 0 {
		return CheckFailed
	}
	return CheckPassed
}

// scanRevisions closes the reader on scan failure before waiting, so a
// producer blocked on a full pipe can terminate.
func scanRevisions(cmd *exec.Cmd, prefix string) ([]string, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var lines []string
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && strings.HasPrefix(line, prefix) {
			lines = append(lines, line[len(prefix):])
		}
	}
	_ = stdout.Close()
	waitErr := cmd.Wait()
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if waitErr != nil {
		return nil, waitErr
	}
	return lines, nil
}

func fetchBlobsInPartialClone(commits []string) error {
	if len(commits) == 0 || !repository.Config().GetBool("remote.origin.promisor", false) {
		return nil
	}

	// Restrict traversal to the selected snapshots. Keep commits even
	// when they did not change po/, and avoid argv limits for large ranges.
	cmd := exec.Command("git", "rev-list", "--objects", "--missing=print",
		"--no-walk=unsorted", "--sparse", "--stdin", "--", "po/")
	cmd.Dir = repository.GitDir()
	cmd.Stdin = strings.NewReader(strings.Join(commits, "\n") + "\n")
	var fetchRevListStderr bytes.Buffer
	cmd.Stderr = &fetchRevListStderr
	blobList, err := scanRevisions(cmd, "?")
	if err != nil {
		if msg := strings.TrimSpace(fetchRevListStderr.String()); msg != "" {
			return fmt.Errorf("%w\n%s", err, msg)
		}
		return err
	}
	if len(blobList) == 0 {
		log.Infof("no missing blobs of po/* in partial clone")
		return nil
	}

	cmd = exec.Command("git",
		"-c", "fetch.negotiationAlgorithm=noop",
		"fetch", "origin",
		"--no-tags",
		"--no-write-fetch-head",
		"--recurse-submodules=no",
		"--filter=blob:none",
		"--stdin",
	)
	out, err := sendBlobIDs(cmd, blobList)
	if err != nil {
		return err
	}
	log.Debugf("successfully fetched %d missing blob(s) in a batch from partial clone",
		len(blobList))
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		log.Info(scanner.Text())
	}
	return scanner.Err()
}

func sendBlobIDs(cmd *exec.Cmd, blobs []string) ([]byte, error) {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	for _, blob := range blobs {
		if _, err = io.WriteString(stdin, blob+"\n"); err != nil {
			break
		}
	}
	closeErr := stdin.Close()
	if waitErr := cmd.Wait(); waitErr != nil {
		return nil, waitErr
	}
	if err != nil {
		return nil, fmt.Errorf("fail to write blob id to git-fetch: %w", err)
	}
	return out.Bytes(), closeErr
}

// CmdCheckCommits implements check-commits sub command.
func CmdCheckCommits(args ...string) CheckResult {
	window, err := parseCommitWindow(flag.CommitWindow())
	if err != nil {
		log.Error(err)
		return CheckError
	}
	if err := repository.RequireOpened(); err != nil {
		log.Errorf("check-commits requires a git repository: %s", err)
		return CheckError
	}

	var (
		cmdArgs = []string{
			"git",
			"rev-list",
		}
		maxCommits  int
		hasDashDash = false
	)

	if max, err := strconv.ParseInt(os.Getenv("MAX_COMMITS"), 10, 32); err == nil {
		maxCommits = int(max)
	} else {
		maxCommits = defaultMaxCommits
	}
	if len(args) > 0 {
		// GitHub Actions may pass 40-digit (or 64-digit for SHA-256) zero oid
		// as source commit in commit range like "<000...0000>..<commit>", We
		// need to strip the leading zeros for git-rev-list to work.
		re := regexp.MustCompile(`^(0{40,}\.\.)`)
		for _, arg := range args {
			if re.MatchString(arg) {
				arg = re.ReplaceAllString(arg, "")
			}
			if arg == "--" {
				hasDashDash = true
			}
			cmdArgs = append(cmdArgs, arg)
		}
	} else {
		cmdArgs = append(cmdArgs, "HEAD@{u}..HEAD")
	}
	if !hasDashDash {
		cmdArgs = append(cmdArgs, "--")
	}
	cmd := exec.Command(cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = repository.GitDir()
	var revListStderr bytes.Buffer
	cmd.Stderr = &revListStderr
	commits, err := scanRevisions(cmd, "")
	if err != nil {
		logRevListError(err, revListStderr.Bytes())
		return CheckError
	}
	nr := len(commits)
	if nr == 0 {
		log.Infoln("no commit checked.")
		return CheckPassed
	}
	if maxCommits <= 0 {
		reportDiagnostics("Commit limit", log.ErrorLevel, reportFiltered, "",
			[]diagnostic{{Message: fmt.Sprintf("MAX_COMMITS must be positive (got %d)", maxCommits)}},
			diagnosticDetail{Label: "Fix", Lines: []string{"Unset MAX_COMMITS or set it to a positive integer."}})
		return CheckError
	}
	interactive := isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
	return checkCommitRange(commits, maxCommits, interactive, GetUserInput, window)
}

func checkCommitRange(commits []string, maxCommits int, interactive bool, ask func(string, string) string, window int64) CheckResult {
	nr := len(commits)
	if nr > maxCommits {
		if flag.Force() || !interactive {
			reportDiagnostics("Commit limit", log.WarnLevel, reportFiltered, "",
				[]diagnostic{{Message: fmt.Sprintf("checking only the first %d of %d commits", maxCommits, nr)}},
				diagnosticDetail{Label: "Limit", Lines: []string{fmt.Sprintf("MAX_COMMITS=%d", maxCommits)}},
				diagnosticDetail{Label: "Impact", Lines: []string{fmt.Sprintf("skipping %d due to this limit", nr-maxCommits)}})
			ReportDiagnostic("", log.InfoLevel, "",
				fmt.Sprintf("Fix: Increase MAX_COMMITS to %d and rerun the same command.", nr))
			commits = commits[:maxCommits]
		} else {
			prompt := fmt.Sprintf("too many commits to check (%d > %d), continue to run? (y/N)", nr, maxCommits)
			if !AnswerIsTrue(ask(prompt, "no")) {
				return CheckError
			}
		}
	}

	// Fetch missing objects ("po/*") in partial clone
	if err := fetchBlobsInPartialClone(commits); err != nil {
		log.Warnf("fail to fetch missing blob in batch from partial clone: %s", err)
		log.Info("Continuing with on-demand object retrieval.")
	}

	return checkCommits(nr, commits, window)
}

// The comparison keys belong to a commit, not a raw byte string: the same
// bytes can represent different names under different commit encodings.
type mappedIdentities struct {
	author, committer string
}

func mapCommitRange(commits []string) (map[string]*mappedIdentities, error) {
	// Uppercase placeholders ask Git to apply mailmap even with log.mailmap=false.
	cmd := exec.Command("git", "log", "--no-walk=unsorted", "--stdin", "--no-patch",
		"--no-notes", "--no-show-signature", "--encoding=UTF-8",
		"--format=%H%x00%aN <%aE>%x00%cN <%cE>")
	result := make(map[string]*mappedIdentities, len(commits))
	for _, oid := range commits {
		result[oid] = nil
	}
	err := runMailmapGit("log", cmd, commits, func(line string) error {
		fields := strings.Split(line, "\x00")
		if len(fields) != 3 || !validMappedContact(fields[1]) || !validMappedContact(fields[2]) {
			return fmt.Errorf("invalid identity record from git log")
		}
		oid := fields[0]
		if pair, expected := result[oid]; !expected || pair != nil {
			return fmt.Errorf("unexpected or duplicate commit from git log: %q", oid)
		}
		result[oid] = &mappedIdentities{author: fields[1], committer: fields[2]}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func checkCommits(total int, commits []string, window int64) CheckResult {
	result := CheckPassed
	var (
		pass           = 0
		fail           = 0
		nr             = len(commits)
		tipCommit      = commits[0]
		poDeleted      = make(map[string]bool)
		groups         = make(translationGroups)
		advice         emailAdvice
		mappedByCommit map[string]*mappedIdentities
	)
	if !flag.NoUseMailmap() {
		var err error
		mappedByCommit, err = mapCommitRange(commits)
		if err != nil {
			log.Warnf("%v; using original identities for the entire range", err)
		}
	}

	for i := 0; i < nr; i++ {
		var (
			commit         = commits[i]
			notL10nChanges []string
			l10nChanges    []string
		)

		// Get file changes of the commit
		changes, deleted, ok := getCommitChanges(commit)
		if !ok {
			result = CheckError
			fail++
			break
		}
		for _, change := range changes {
			if !strings.HasPrefix(change, PoDir+"/") && change != l10nWorkflow {
				notL10nChanges = append(notL10nChanges, change)
			} else if change == "po/TEAMS" {
				l10nChanges = append(l10nChanges, change)
			} else if strings.HasSuffix(change, ".po") {
				l10nChanges = append(l10nChanges, change)
				poDeleted[change] = poDeleted[change] || deleted[change]
			}
		}

		pathResult, stop := checkCommitNotL10nChanges(notL10nChanges, l10nChanges)
		current := pathResult
		var files commitFileDiagnostics
		if !stop {
			for _, fileName := range l10nChanges {
				if !deleted[fileName] {
					current = current.Merge(files.checkCommitL10nFile(commit, fileName))
				}
			}
		}
		if len(notL10nChanges) > 0 {
			reportOutsidePaths(commit, notL10nChanges, pathResult, stop, i+1 < total)
		}
		reportDiagnostics("Team configuration", log.ErrorLevel, reportFiltered, "", files.teams)
		ReportDiagnostic("File access", log.ErrorLevel, "", files.access...)
		if !stop {
			workflowOnly := len(changes) == 1 && changes[0] == l10nWorkflow
			mapped := mappedByCommit[commit]
			info, logResult := checkCommitLog(commit, workflowOnly, &advice, mapped)
			current = current.Merge(logResult)
			if !info.isMerge && info.author.timestamp >= 0 {
				author := info.author.raw
				if mapped != nil && author != "" {
					author = mapped.author
				}
				if info.rootPaths != "" {
					l10nChanges = strings.Split(info.rootPaths, "\x00")
				}
				for _, file := range l10nChanges {
					groups.add(file, author, commit, info.author.timestamp)
				}
			}
		}
		result = result.Merge(current)
		if current != CheckPassed {
			fail++
		} else if !stop {
			pass++
		}
		if stop {
			break
		}
	}

	if violations := groups.report(window); violations > 0 {
		result = result.Merge(CheckFailed)
		log.Infof("checking commits: %d passed, %d failed, %d skipped. Translation window violations: %d.",
			pass, fail, total-pass-fail, violations)
	} else if total > pass+fail {
		log.Infof("checking commits: %d passed, %d failed, %d skipped.", pass, fail, total-pass-fail)
	} else if fail != 0 {
		log.Infof("checking commits: %d passed, %d failed.", pass, fail)
	} else {
		log.Infof("checking commits: %d passed.", pass)
	}

	// We can disable this check using "--pot-file=no".
	poFiles := []string{}
	for file, deleted := range poDeleted {
		// A later commit or a merge can restore a deleted translation.
		// Only skip the final comparison if the tip confirms its absence.
		if deleted {
			entry, err := exec.Command("git", "--literal-pathspecs", "ls-tree", "-z", tipCommit, "--", file).Output()
			if err == nil && len(entry) == 0 {
				continue
			}
		}
		poFiles = append(poFiles, file)
	}
	return result.Merge(CheckUnfinishedPoFiles(tipCommit, poFiles))
}
