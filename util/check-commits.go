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
	"sort"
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

// Classify outside changes separately from the caller's traversal policy.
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
	session *checkSession
	teams   []diagnostic
	access  []string
	// Complete ranges read the previous registry by validated blob ID.
	previousTeams map[string]bool
}

func (c treeChange) modeOnly() bool {
	return c.oldOID != "" && c.oldOID == c.newOID
}

func (d *commitFileDiagnostics) checkBlob(commit string, change treeChange, oid string, filters map[string]string) CheckResult {
	fileName := change.path
	tmpFile := &FileRevision{
		modeOnly: change.modeOnly(),
		blobOID:  oid,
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
	if oid != "" && !catalogPath(fileName) {
		// Nested PO files have no project, locale or template requirements.
		prompt := fmt.Sprintf("[%s@%s]", fileName, AbbrevCommit(commit))
		if d.session == nil || !d.session.formatsEnabled() {
			return reportPoSyntax(filePath, prompt)
		}
		native := collectPoSyntax(filePath)
		data, err := os.ReadFile(filePath)
		if err != nil {
			(poAssessment{native: native, extractionErr: err}).report(prompt)
			return CheckError
		}
		a := d.session.assessFormats(native, tmpFile, locale, data)
		a.report(prompt)
		return a.status
	}
	if filter, ok := filters[fileName]; ok {
		tmpFile.filter = &filter
	}
	prompt := fmt.Sprintf("[%s@%s]",
		locale+".po",
		AbbrevCommit(commit))
	// Do not compare with POT template for tmpFile, because:
	// 1. we only know path of tmpfile, not the real PO file, fail to build POT,
	// 2. the temporary PO file is translated based on a history POT template.
	if d.session != nil {
		if d.session.git != nil {
			prompt = fmt.Sprintf("[%s@%s]", fileName, AbbrevCommit(commit))
		}
		return d.session.checkPoFileWithPrompt(locale, false, prompt, tmpFile)
	}
	return CheckPoFileWithPrompt(locale, false, prompt, tmpFile)
}

func (d *commitFileDiagnostics) checkCommitTeams(commit, fileName, filePath string) CheckResult {
	teams, syntax, readErr := parseTeams(filePath, true)
	var findings []diagnostic
	for _, err := range syntax {
		findings = append(findings, diagnostic{Message: err.Error()})
	}
	existing := d.previousTeams
	var parentErr error
	if existing == nil {
		existing, parentErr = previousTeamLanguages(commit, fileName)
	}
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

	return fetchBlobIDs(blobList)
}

func fetchBlobIDs(blobList []string) error {
	cmd := exec.Command("git",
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

// CmdCheckCommits checks whole commits selected by revisions and Git pathspecs.
func CmdCheckCommits(revisions, paths []string) CheckResult {
	return CmdCheckCommitsWithPot(revisions, paths, "")
}

// CmdCheckCommitsWithPot receives only the command-line POT option.
func CmdCheckCommitsWithPot(revisions, paths []string, option string) CheckResult {
	return new(CheckInvocation).CheckCommits(revisions, paths, option)
}

func (inv *CheckInvocation) CheckCommits(revisions, paths []string, option string) CheckResult {
	return inv.CheckCommitsWithPolicy("auto", revisions, paths, option)
}

func (inv *CheckInvocation) CheckCommitsWithPolicy(policy string, revisions, paths []string, option string) (result CheckResult) {
	inv.SummaryShown = false
	defer inv.trackWarnings()()
	if inv.MarkdownPreview != nil {
		inv.MarkdownPreview.reset()
	}
	if inv.ReportFormat != "" {
		defer inv.stopReport()
		defer func() { result = inv.finishReport(result) }()
		if inv.PreflightError != nil {
			log.Error(inv.PreflightError)
			return CheckError
		}
	}
	s := &checkSession{invocation: inv}
	switch policy {
	case "auto":
		var err error
		s, err = inv.commitSession(flag.GitHubActionEvent(), option)
		if err != nil {
			log.Error(err)
			return CheckError
		}
	case "generic":
		// Keep the actual event for CI reporting and range handling.
	default:
		log.Errorf("unknown check-commits policy %q", policy)
		return CheckError
	}
	window, err := parseCommitWindow(flag.CommitWindow())
	if err != nil {
		log.Error(err)
		return CheckError
	}
	if err := repository.RequireOpened(); err != nil {
		log.Errorf("check-commits requires a git repository: %s", err)
		return CheckError
	}

	maxCommits := defaultMaxCommits
	if max, err := strconv.ParseInt(os.Getenv("MAX_COMMITS"), 10, 32); err == nil {
		maxCommits = int(max)
	}

	if len(revisions) == 0 {
		revisions = []string{"HEAD@{u}..HEAD"}
	}
	pr, err := resolvePR(revisions, paths)
	if err != nil {
		log.Errorf("Incomplete range coverage: %v", err)
		return CheckError
	}
	if pr != nil {
		revisions = []string{pr.base + ".." + pr.head}
	}
	// Only revisions can have an all-zero starting OID from GitHub Actions.
	zeroBase := regexp.MustCompile(`^0{40,}\.\.`)
	cmdArgs := []string{"rev-list"}
	for _, rev := range revisions {
		cmdArgs = append(cmdArgs, zeroBase.ReplaceAllString(rev, ""))
	}
	cmdArgs = append(cmdArgs, "--")
	cmdArgs = append(cmdArgs, paths...)
	cmd := exec.Command("git", cmdArgs...)
	// Resolve pathspecs from the caller's directory, just like git rev-list.
	if len(paths) == 0 || repository.IsBare() {
		cmd.Dir = repository.GitDir()
	}
	var revListStderr bytes.Buffer
	cmd.Stderr = &revListStderr
	commits, err := scanRevisions(cmd, "")
	if err != nil {
		logRevListError(err, revListStderr.Bytes())
		return CheckError
	}
	if inv.ReportFormat != "" {
		inv.startReport()
	}
	nr := len(commits)
	if pr != nil {
		pr.total = nr
		defer pr.policy.cleanup()
		defer func() { pr.report(result) }()
	}
	if nr == 0 {
		if pr != nil {
			// A unique merge base equal to H proves H is reachable from B.
			if pr.mergeBase != pr.head {
				executionLog().Error("Incomplete range coverage: unexpected empty revision list")
				return CheckError
			}
			// Identical endpoints prove the final diff is empty.
			pr.finalPathsKnown = true
		}
		log.Infoln("no commit checked.")
		return CheckPassed
	}
	if maxCommits <= 0 {
		outputFor(CheckError).reportDiagnostics("Commit limit", log.ErrorLevel, reportFiltered, "",
			[]diagnostic{{Message: fmt.Sprintf("MAX_COMMITS must be positive (got %d)", maxCommits)}},
			diagnosticDetail{Label: "Fix", Lines: []string{"Unset MAX_COMMITS or set it to a positive integer."}})
		return CheckError
	}
	interactive := isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
	return s.checkCommitRange(commits, maxCommits, interactive, GetUserInput, window, pr)
}

func (s *checkSession) checkCommitRange(commits []string, maxCommits int, interactive bool, ask func(string, string) string, window int64, pr *prCoverage) CheckResult {
	nr := len(commits)
	if nr > maxCommits {
		if pr != nil {
			pr.incomplete = append(pr.incomplete, fmt.Sprintf("%d commits exceed MAX_COMMITS=%d; increase the limit and retry", nr, maxCommits))
			return CheckError
		}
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
	if pr == nil {
		if err := fetchBlobsInPartialClone(commits); err != nil {
			log.Warnf("fail to fetch missing blob in batch from partial clone: %s", err)
			log.Info("Continuing with on-demand object retrieval.")
		}
	}

	return s.checkCommits(nr, commits, window, pr)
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

// Only suppress inherited header checks when every observed change
// preserves the same blob.
func (s *checkSession) recordCatalogChange(change treeChange) {
	path := change.path
	if s.modeOnly == nil {
		s.modeOnly = make(map[string]string)
	}
	oid, seen := s.modeOnly[path]
	if change.modeOnly() && (!seen || oid == change.newOID) {
		s.modeOnly[path] = change.newOID
	} else {
		s.modeOnly[path] = ""
	}
}

// Keep the original path rules outside complete two-dot ranges.
func (s *checkSession) checkChangedFiles(commit string, changes []treeChange, poDeleted map[string]bool, allowStop, more bool) ([]string, CheckResult, bool) {
	var outside, l10n []string
	files := commitFileDiagnostics{session: s}
	result := CheckPassed
	for _, change := range changes {
		path := change.path
		if !strings.HasPrefix(path, PoDir+"/") && path != l10nWorkflow {
			outside = append(outside, path)
			continue
		}
		if strings.HasSuffix(path, ".po") {
			s.recordCatalogChange(change)
			poDeleted[path] = poDeleted[path] || change.status == 'D'
		} else if s.standalonePot(change) {
			if s.potPaths != nil {
				s.potPaths = append(s.potPaths, path)
			}
			l10n = append(l10n, path)
			result = result.Merge(s.potTrees.checkPot(commit, change))
			continue
		} else if path != "po/TEAMS" {
			continue
		}
		l10n = append(l10n, path)
		if change.status != 'D' {
			result = result.Merge(files.checkBlob(commit, change, "", nil))
		} else if path == "po/TEAMS" {
			// A deleted catalog has no translation to validate. Losing
			// the team registry must still block the change.
			files.teams = append(files.teams, diagnostic{
				Message: fmt.Sprintf("commit %s: cannot delete po/TEAMS", AbbrevCommit(commit)),
			})
			result = result.Merge(CheckFailed)
		}
	}
	pathResult, stop := checkCommitNotL10nChanges(outside, l10n)
	stop = stop && allowStop
	if len(outside) > 0 {
		reportOutsidePaths(commit, outside, pathResult, stop, more)
	}
	reportDiagnostics("Team configuration", log.ErrorLevel, reportFiltered, "", files.teams)
	outputFor(CheckError).reportResultMessages("File access", log.ErrorLevel, "", files.access, true)
	return l10n, result.Merge(pathResult), stop
}

func (s *checkSession) checkCommits(total int, commits []string, window int64, pr *prCoverage) CheckResult {
	result := CheckPassed
	var (
		pass           = 0
		fail           = 0
		tipCommit      = commits[0]
		poDeleted      = make(map[string]bool)
		groups         = make(translationGroups)
		advice         emailAdvice
		mappedByCommit map[string]*mappedIdentities
	)
	if pr != nil {
		pr.session = s
		if s.regressionsEnabled() {
			pr.edits = make(map[string]int)
			s.report = newRangeReport()
			if s.invocation != nil {
				s.report.preview = s.invocation.MarkdownPreview
			}
			s.report.section("Commit checks", nil)
		}
		tipCommit = pr.head
		pr.history = make(map[string]*commitRecord, total)
		if s.report != nil && !log.IsLevelEnabled(log.DebugLevel) {
			log.Infof("Range history: %s..%s (%s)", AbbrevCommit(pr.base), AbbrevCommit(pr.head), reportCount(total, "commit"))
		} else {
			log.Infof("Range history: %s..%s", pr.base, pr.head)
		}
	}
	s.unicodeHead = tipCommit
	s.beginFormats(tipCommit)
	defer s.drainFormats()
	var records []*prCommit
	var uncertain bool
	if pr != nil && s.policy == trustedGitProject {
		records = make([]*prCommit, len(commits))
		for i, oid := range commits {
			entry, parsed := readCommitLog(oid)
			records[i] = &prCommit{entry: entry, parsed: parsed}
			if entry != nil {
				records[i].collectContacts()
			}
		}
		if !flag.NoUseMailmap() {
			data, err := pr.baseMailmap()
			if err != nil {
				pr.incomplete = append(pr.incomplete, fmt.Sprintf("cannot read base .mailmap: %v", err))
				result = CheckError
				uncertain = true
			} else if len(data) > 0 {
				if err := mapPRContacts(data, records); err != nil {
					log.Warnf("cannot map PR contacts: %v; using original identities for the entire range", err)
					uncertain = true
				}
			}
		}
	} else if !flag.NoUseMailmap() {
		var err error
		mappedByCommit, err = mapCommitRange(commits)
		if err != nil {
			log.Warnf("%v; using original identities for the entire range", err)
		}
	}

	for i, commit := range commits {
		record := &commitRecord{result: CheckError}
		if pr != nil {
			pr.history[commit] = record
		}
		var entry *commitLog
		var parsed bool
		if records != nil {
			entry, parsed = records[i].entry, records[i].parsed
		} else {
			entry, parsed = readCommitLog(commit)
		}
		if entry == nil {
			result = CheckError
			fail++
			if pr == nil {
				break
			}
			pr.incomplete = append(pr.incomplete, "cannot read commit "+commit)
			continue
		}
		record.parents, _ = entry.Meta["parent"].([]string)
		var tipPO map[string]bool
		if pr == nil && commit == tipCommit {
			tipPO = poDeleted
		}
		changes, err := s.getCommitChanges(commit, record.parents, tipPO)
		if err != nil {
			executionLog().Errorf("commit %s: %v", AbbrevCommit(commit), err)
			result = CheckError
			fail++
			if pr == nil {
				break
			}
			pr.incomplete = append(pr.incomplete, err.Error())
			continue
		}
		// Stopping here could skip the root's message or miss
		// translations inherited from a merge's parents.
		var l10nChanges []string
		var current CheckResult
		var stop bool
		if pr != nil {
			if pr.edits != nil {
				for _, change := range changes {
					if catalogPath(change.path) && !change.modeOnly() {
						pr.edits[change.path]++
					}
				}
			}
			l10nChanges, current = pr.checkTree("history", commit, record.parents, changes, poDeleted)
		} else {
			l10nChanges, current, stop = s.checkChangedFiles(commit, changes, poDeleted, len(record.parents) == 1, i+1 < total)
		}
		if !stop {
			workflowOnly := len(changes) == 1 && changes[0].path == l10nWorkflow
			mapped := mappedByCommit[commit]
			if records != nil && records[i].mapped.author != "" {
				mapped = &records[i].mapped
			}
			info, logResult := entry.check(workflowOnly, &advice, mapped)
			current = current.Merge(logResult)
			if records != nil {
				current = current.Merge(records[i].checkSigners(info, uncertain))
			}
			if !parsed {
				current = current.Merge(CheckFailed)
			}
			if !info.isMerge && info.author.timestamp >= 0 {
				author := info.author.raw
				if mapped != nil && author != "" {
					author = mapped.author
				}
				for _, file := range l10nChanges {
					groups.add(file, author, commit, info.author.timestamp)
				}
			}
		}
		record.result = current
		if pr != nil && current == CheckError {
			pr.incomplete = append(pr.incomplete, "history check failed for "+commit)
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

	violations := groups.report(window, s.report)
	if violations > 0 {
		result = result.Merge(CheckFailed)
	}
	if s.report != nil {
		s.report.pass = pass
		s.report.fail = fail
	} else if violations > 0 {
		log.Infof("checking commits: %d passed, %d failed, %d skipped. Translation window violations: %d.",
			pass, fail, total-pass-fail, violations)
	} else if total > pass+fail {
		log.Infof("checking commits: %d passed, %d failed, %d skipped.", pass, fail, total-pass-fail)
	} else if fail != 0 {
		log.Infof("checking commits: %d passed, %d failed.", pass, fail)
	} else {
		log.Infof("checking commits: %d passed.", pass)
	}

	if pr != nil {
		if s.report != nil {
			s.report.section("File checks", nil)
		}
		result = result.Merge(pr.checkFinal(poDeleted))
		s.regressions = pr.planRegressions()
		pr.reportEdits()
		template := pr.policy.checkTemplates(pr.head, poDeleted, s)
		if template == CheckError {
			pr.incomplete = append(pr.incomplete, "final template comparison failed")
		}
		return result.Merge(template).Merge(s.drainUnicode())
	}

	// Merges omit changes inherited from a parent in the history walk.
	if len(s.potPaths) > 0 {
		tip, err := s.potTrees.snapshot(tipCommit)
		if err != nil {
			executionLog().Error(err)
			result = CheckError
		} else {
			for _, name := range s.potPaths {
				if c, ok := tip.entries[name]; ok && c.newMode == "100644" && !tip.checksFor(name).content {
					result = result.Merge(s.potTrees.checkPot(tipCommit, c))
				}
			}
		}
	}
	// We can disable this check using "--pot-file=no".
	poFiles := []string{}
	for file, deleted := range poDeleted {
		if s.policy != genericProject && !catalogPath(file) {
			continue
		}
		// A later commit or a merge can restore a deleted translation.
		// Only skip the final comparison if the tip confirms its absence.
		if deleted {
			entry, err := exec.Command("git", "--literal-pathspecs", "ls-tree", "--full-tree", "-z", tipCommit, "--", file).Output()
			if err != nil {
				executionLog().Errorf("cannot check %q in %s: %v", file, tipCommit, err)
				result = CheckError
				continue
			}
			if len(entry) == 0 {
				continue
			}
		}
		poFiles = append(poFiles, file)
	}
	sort.Strings(poFiles)
	return result.Merge(s.checkUnfinishedBlobs(tipCommit, poFiles, nil)).Merge(s.drainUnicode())
}
