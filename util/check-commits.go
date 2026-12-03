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
	sobPrefix             = "Signed-off-by:"
	defaultEncoding       = "utf-8"
)

func getCommitChanges(commit string) ([]string, bool) {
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
		"--name-only",
		commit)
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Errorf("commit %s: fail to run git-diff-tree: %s", AbbrevCommit(commit), err)
		return nil, false
	}
	buffer, err := io.ReadAll(stdout)
	if err != nil {
		return nil, false
	}
	for i, file := range strings.Split(string(buffer), "\000") {
		if i == 0 || file == "" {
			continue
		}
		changes = append(changes, file)
	}
	if err = cmd.Wait(); err != nil {
		log.Errorf("commit %s: fail to run git-diff-tree: %s", AbbrevCommit(commit), err)
		return nil, false
	}
	if len(buffer) == 0 {
		// The default diff omits merge and root commits. Check TEAMS in
		// those commits without changing how other files are selected.
		out, err := exec.Command("git", "diff-tree", "--root", "-m", "--first-parent", "-r",
			"--no-commit-id", "--name-only", "--diff-filter=AMT", commit, "--", "po/TEAMS").Output()
		if err != nil {
			log.Errorf("commit %s: fail to check changes to po/TEAMS: %s", AbbrevCommit(commit), err)
			return nil, false
		}
		if len(out) > 0 {
			changes = append(changes, "po/TEAMS")
		}
	}
	return changes, true
}

// checkCommitNotL10nChanges reports changes outside po/ and whether to stop processing
// further commits (brk). It only returns slices; it does not report or log.
func checkCommitNotL10nChanges(commit string, notL10nChanges, l10nChanges []string) (errs, warns []string, brk bool) {
	if len(notL10nChanges) == 0 {
		return nil, nil, false
	}
	msg := bytes.NewBuffer(nil)
	msg.WriteString(fmt.Sprintf("commit %s: found changes beyond \"%s/\" directory:\n",
		AbbrevCommit(commit), PoDir))
	for _, change := range notL10nChanges {
		msg.WriteString("\t\t")
		msg.WriteString(change)
		msg.WriteString("\n")
	}
	if len(l10nChanges) == 0 && flag.GitHubActionEvent() != "" {
		brk = true // not l10n commit, and stop parsing other commits.
		switch flag.GitHubActionEvent() {
		case "push":
			warns = append(warns,
				msg.String(),
				fmt.Sprintf(`commit %s: break because this commit is not for git-l10n`,
					AbbrevCommit(commit)))
		case "pull_request":
			fallthrough
		case "pull_request_target":
			fallthrough
		default:
			errs = append(errs,
				msg.String(),
				fmt.Sprintf(`commit %s: break because this commit is not for git-l10n`,
					AbbrevCommit(commit)))
		}
		return errs, warns, true
	}
	errs = append(errs, msg.String())
	return errs, warns, false
}

// checkCommitL10nFile checks one path under po/ (TEAMS or *.po) at the given commit.
// isTipCommit is true when this commit is the newest in the checked rev-list that touched fileName.
// ok is false when PO checks fail; errs holds checkout or TEAMS parse errors.
func checkCommitL10nFile(commit, fileName string, isTipCommit bool) (ok bool, errs []string) {
	ok = true
	tmpFile := &FileRevision{
		Revision:    commit,
		File:        fileName,
		IsTipCommit: isTipCommit,
	}
	defer tmpFile.Cleanup()
	filePath, err := tmpFile.GetFile()
	if err != nil || filePath == "" {
		errs = append(errs,
			fmt.Sprintf("commit %s: fail to checkout %s of revision %s: %s",
				AbbrevCommit(commit), tmpFile.File, tmpFile.Revision, err))
		return ok, errs
	}

	if fileName == "po/TEAMS" {
		teams, teamErrors := parseTeams(filePath, true)
		existingLanguages, err := previousTeamLanguages(commit, fileName)
		if err != nil {
			teamErrors = append(teamErrors, fmt.Errorf("fail to read %s from first parent: %w", fileName, err))
		} else {
			teamErrors = append(teamErrors, checkNewTeams(teams, existingLanguages)...)
		}
		for _, err := range teamErrors {
			errs = append(errs, fmt.Sprintf("commit %s: %s", AbbrevCommit(commit), err))
		}
		return ok, errs
	}
	locale := strings.TrimSuffix(filepath.Base(fileName), ".po")
	prompt := fmt.Sprintf("[%s@%s]",
		locale+".po",
		AbbrevCommit(commit))
	// Do not compare with POT template for tmpFile, because:
	// 1. we only know path of tmpfile, not the real PO file, fail to build POT,
	// 2. the temporary PO file is translated based on a history POT template.
	if !CheckPoFileWithPrompt(locale, false, prompt, tmpFile) {
		// Error errs in CheckPoFileWithPrompt() have been output already,
		// mark ok as false
		ok = false
	}
	return ok, errs
}

func fetchBlobsInPartialClone(args []string) error {
	var (
		maxCommits int
		blobList   []string
		cmd        *exec.Cmd
		scanner    *bufio.Scanner
		out        []byte
	)

	// Check if repo is partial clone
	if !repository.Config().GetBool("remote.origin.promisor", false) {
		return nil
	}

	cmdArgs := []string{
		"git",
		"rev-list",
		"--objects",
		"--missing=print",
	}

	if max, err := strconv.ParseInt(os.Getenv("MAX_COMMITS"), 10, 32); err == nil {
		maxCommits = int(max)
	} else {
		maxCommits = defaultMaxCommits
	}
	cmdArgs = append(cmdArgs, fmt.Sprintf("--max-count=%d", maxCommits))

	if len(args) > 0 {
		re := regexp.MustCompile(`^(0{40,}\.\.)`)
		for _, arg := range args {
			if re.MatchString(arg) {
				arg = re.ReplaceAllString(arg, "")
			}
			cmdArgs = append(cmdArgs, arg)
		}
	} else {
		cmdArgs = append(cmdArgs, "HEAD@{u}..HEAD")
	}
	cmdArgs = append(cmdArgs, "--", "po/")
	cmd = exec.Command(cmdArgs[0], cmdArgs[1:]...)
	var fetchRevListStderr bytes.Buffer
	cmd.Stderr = &fetchRevListStderr
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return err
	}

	scanner = bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "?") {
			blobList = append(blobList, line[1:])
		}
	}
	if err = cmd.Wait(); err != nil {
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
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}

	go func() {
		defer stdin.Close()
		for _, blob := range blobList {
			if _, err := io.WriteString(stdin, blob); err != nil {
				log.Fatalf("fail to write blob id to git-fetch: %s", err)
			}
			if _, err := io.WriteString(stdin, "\n"); err != nil {
				log.Fatalf("fail to write blob id to git-fetch: %s", err)
			}
		}
	}()

	out, err = cmd.CombinedOutput()
	if err != nil {
		return err
	}
	log.Debugf("successfully fetched %d missing blob(s) in a batch from partial clone",
		len(blobList))
	scanner = bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		log.Info(scanner.Text())
	}
	return nil
}

// CmdCheckCommits implements check-commits sub command.
func CmdCheckCommits(args ...string) bool {
	if err := repository.RequireOpened(); err != nil {
		log.Errorf("check-commits requires a git repository: %s", err)
		return false
	}

	var (
		commits = []string{}
		cmdArgs = []string{
			"git",
			"rev-list",
		}
		maxCommits  int
		err         error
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
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		logRevListError(err, revListStderr.Bytes())
		return false
	}
	if err = cmd.Start(); err != nil {
		logRevListError(err, revListStderr.Bytes())
		return false
	}
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		if line != "" {
			commits = append(commits, line)
		}
		if err != nil {
			break
		}
	}
	err = cmd.Wait()
	if err != nil {
		logRevListError(err, revListStderr.Bytes())
		return false
	}
	nr := len(commits)
	if nr == 0 {
		log.Infoln("no commit checked.")
		return true
	}
	if nr > maxCommits {
		if flag.Force() {
			nr = maxCommits
		} else if !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stdout.Fd()) {
			log.Warnf("too many commits to check (%d > %d), check args or use option --force",
				len(commits), maxCommits)
			nr = maxCommits
		} else {
			answer := GetUserInput(fmt.Sprintf("too many commits to check (%d > %d), continue to run? (y/N)",
				len(commits), maxCommits),
				"no")
			if !AnswerIsTrue(answer) {
				return false
			}
		}
	}

	// Fetch missing objects ("po/*") in partial clone
	if err = fetchBlobsInPartialClone(args); err != nil {
		log.Warnf("fail to fetch missing blob in batch from partial clone: %s", err)
	}

	return checkCommits(commits[0:nr]...)
}

func checkCommits(commits ...string) bool {
	var (
		pass      = 0
		fail      = 0
		nr        = len(commits)
		tipCommit = commits[0]
		poMaps    = make(map[string]bool)
		// fileTipCommitInRange maps each path touched in the rev-list to the newest commit
		// in that list that modified it. git rev-list yields commits[0] as the range tip
		// (newest); we walk i=0,1,… so the first time we see a path is its latest modifier
		// within the checked commits—useful to treat tip vs older snapshots differently.
		fileTipCommitInRange = make(map[string]string)
	)

	for i := 0; i < nr; i++ {
		var (
			commit         = commits[i]
			changes        []string
			notL10nChanges []string
			l10nChanges    []string
			ok             bool
			brk            bool
		)

		// Get file changes of the commit
		changes, ok = getCommitChanges(commit)
		if !ok {
			fail++
			break
		}
		for _, change := range changes {
			// First occurrence of this path while walking from tip toward older commits:
			// record that commit as the path's "latest in range" (same as tipCommit for paths
			// only touched on the newest commit in the slice).
			if _, seen := fileTipCommitInRange[change]; !seen {
				fileTipCommitInRange[change] = commit
			}
			if !strings.HasPrefix(change, PoDir+"/") && change != ".github/workflows/l10n.yml" {
				notL10nChanges = append(notL10nChanges, change)
			} else if change == "po/TEAMS" {
				l10nChanges = append(l10nChanges, change)
			} else if strings.HasSuffix(change, ".po") {
				l10nChanges = append(l10nChanges, change)
				poMaps[change] = true
			}
		}

		// Per-commit file checks (inlined from former checkCommitChanges) so callers can
		// extend logic, e.g. comparing the same po path across commits. A closure keeps
		// defer scoped to this commit instead of the whole checkCommits loop.
		ok, brk = func() (ok bool, brk bool) {
			var (
				errs  []string
				warns []string
			)
			ok = true
			brk = false
			defer func() {
				const title = "Changes outside po/"
				if len(warns) > 0 {
					ReportSection(title, true, log.WarnLevel, "", warns...)
				}
				if len(errs) > 0 {
					ok = false
					ReportSection(title, false, log.InfoLevel, "", errs...)
				}
			}()

			nErrs, nWarns, nBrk := checkCommitNotL10nChanges(commit, notL10nChanges, l10nChanges)
			errs = append(errs, nErrs...)
			warns = append(warns, nWarns...)
			brk = nBrk
			if brk {
				return ok, brk
			}
			for _, fileName := range l10nChanges {
				// fileTipCommitInRange[fileName] == commit iff this iteration is the newest commit
				// in the checked range that modified fileName (see loop over changes above).
				isTipCommit := fileTipCommitInRange[fileName] == commit
				fileOk, fe := checkCommitL10nFile(commit, fileName, isTipCommit)
				errs = append(errs, fe...)
				if !fileOk {
					ok = false
				}
			}
			return ok, brk
		}()

		if !brk {
			ok = checkCommitLog(commit) && ok
		}
		if brk {
			if !ok {
				fail++
			}
			break
		} else {
			if ok {
				pass++
			} else {
				fail++
			}
		}
	}

	if nr > pass+fail {
		log.Infof("checking commits: %d passed, %d failed, %d skipped.", pass, fail, nr-pass-fail)
	} else if fail != 0 {
		log.Infof("checking commits: %d passed, %d failed.", pass, fail)
	} else {
		log.Infof("checking commits: %d passed.", pass)
	}

	// We can disable this check using "--pot-file=no".
	poFiles := []string{}
	potAction := DefaultPotActionUndefined
	for file := range poMaps {
		poFiles = append(poFiles, file)
		if potAction == DefaultPotActionUndefined {
			projectName := getProjectNameFromPoFile(file, tipCommit)
			if projectName == "" {
				continue
			}
			cfg := GetProjectPotConfig(projectName, file)
			potAction = cfg.GetEffectiveAction()
		}
	}
	if len(poFiles) > 0 && potAction != DefaultPotActionNo {
		if ok := CheckUnfinishedPoFiles(tipCommit, poFiles); !ok {
			return false
		}
	}

	return fail == 0
}
