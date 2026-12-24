package util

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
)

// getGitFilterAttribute reads the effective attribute from the index or commit.
func getGitFilterAttribute(relPath, revision string) (string, error) {
	args := []string{"check-attr"}
	if !repository.IsBare() {
		args = append([]string{"-C", repository.WorkDir()}, args...)
	}
	if revision == "" {
		args = append(args, "--cached")
	} else {
		args = append(args, "--source="+revision)
	}
	args = append(args, "-z", "filter", "--", relPath)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git check-attr failed for %s: %w", relPath, err)
	}
	parts := strings.Split(string(out), "\x00")
	if len(parts) != 4 || parts[0] != relPath || parts[1] != "filter" || parts[3] != "" {
		return "", fmt.Errorf("unexpected git check-attr output: %q", out)
	}
	return parts[2], nil
}

// poFilterAttrRelPath resolves a commit path or an absolute working-tree path
// to the repository-relative path used by Git.
func poFilterAttrRelPath(revision, file, contentPath string) (displayPath, relPath string, err error) {
	if revision != "" && file != "" && !filepath.IsAbs(file) {
		displayPath = file
		relPath, err = GetRepoRelPath(file)
		if err != nil {
			if errors.Is(err, ErrOutsideWorktree) {
				return displayPath, "", fmt.Errorf("filter attr path escapes repository: %s", file)
			}
			return displayPath, "", err
		}
		return displayPath, relPath, nil
	}
	displayPath = file
	relPath, err = GetRepoRelPath(contentPath)
	if err != nil {
		if errors.Is(err, ErrOutsideWorktree) {
			return displayPath, "", fmt.Errorf("file %s is not under repository root", contentPath)
		}
		return displayPath, "", err
	}
	return displayPath, relPath, nil
}

func filterIssue(message, fix string, commands ...string) []diagnostic {
	return []diagnostic{{Message: message, Details: []diagnosticDetail{
		{Label: "Fix", Lines: append([]string{fix}, commands...)},
	}}}
}

func filterError(reason, message, fix string, commands ...string) ([]diagnostic, CheckResult) {
	return filterIssue(message, fix, commands...), currentPOFile().executionError(reason)
}

func filterInspection(path, revision string) string {
	if revision == "" {
		return "git check-attr --cached filter -- " + shellPath(path)
	}
	return "git check-attr --source=" + shellPath(revision) + " filter -- " + shellPath(path)
}

// checkPoFilterFormat checks the stored PO against the attribute from the same
// Git snapshot. Commit callers supply the PO they have already parsed.
func checkPoFilterFormat(fr *FileRevision, po *GettextPO) ([]diagnostic, CheckResult) {
	return checkPoFilterSnapshot(fr, po, nil)
}

func checkPoFilterSnapshot(fr *FileRevision, po *GettextPO, malformed []byte) ([]diagnostic, CheckResult) {
	if !repository.Opened() {
		return filterError("repository", "cannot check PO location format: not in a Git repository", "Run the check inside the Git repository.")
	}

	path := fr.File
	if fr.Revision == "" {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return filterError("repository", err.Error(), "Check that the PO path belongs to this repository.")
		}
	}
	displayPath, relPath, err := poFilterAttrRelPath(fr.Revision, fr.File, path)
	if err != nil {
		return filterError("repository", err.Error(), "Check that the PO path belongs to this repository.")
	}

	if fr.Revision == "" {
		data, err := readIndexedPo(relPath)
		if errors.Is(err, errUnmergedPO) {
			return filterError("index", "No stage-0 index entry for "+displayPath, "Resolve the merge conflict and stage the resolved file.")
		}
		if err != nil {
			return filterError("index", fmt.Sprintf("cannot read Git index content for %s: %v", displayPath, err), "Check that the index and staged blob are readable.")
		}
		if data == nil {
			return filterError("index", "No stage-0 index entry for "+displayPath, "Stage the PO file before checking its location comments.")
		}
		if malformed != nil && bytes.Equal(data, malformed) {
			// The same syntax violation was already reported by msgfmt.
			return nil, CheckPassed
		}
		po, err = parsePotEntries(data)
		if err != nil {
			return filterError("index", fmt.Sprintf("cannot parse Git index content for %s: %v", displayPath, err), "Correct the PO syntax and stage the file again.")
		}
		if len(po.Entries) == 0 && !startsWithPoHeader(strings.Split(string(data), "\n")) {
			return filterError("index", "no catalog data in Git index for "+displayPath, "Stage a valid PO catalog.")
		}
	}

	return checkFilterAttribute(po, displayPath, relPath, fr)
}

func checkFilterAttribute(po *GettextPO, displayPath, relPath string, fr *FileRevision) ([]diagnostic, CheckResult) {
	source := "index"
	if fr.Revision != "" {
		source = AbbrevCommit(fr.Revision)
	}
	expected, problem := classifyPoLocations(po, catalogPrompt(displayPath, source))
	if problem != "" {
		return filterIssue(problem, "Use file-only location comments consistently or remove them all."), CheckFailed
	}
	revision := fr.Revision
	var actual string
	if fr.filter != nil {
		actual = *fr.filter
	} else if fr.blobOID != "" {
		// The tree policy already reported unsafe attributes. Never fall
		// back to local overrides for a range snapshot.
		return nil, CheckPassed
	} else {
		var err error
		actual, err = getGitFilterAttribute(relPath, revision)
		if err != nil {
			return filterError("attributes", err.Error(), "Check Git attribute access from the repository root:",
				filterInspection(relPath, revision))
		}
	}
	if actual != expected {
		source := "staged PO"
		if revision != "" {
			source = "PO at " + AbbrevCommit(revision)
		}
		return []diagnostic{{
			Message: "Git filter mismatch for " + displayPath,
			Details: []diagnosticDetail{
				{Label: "Expected", Lines: []string{fmt.Sprintf("%q", expected)}},
				{Label: "Found", Lines: []string{fmt.Sprintf("%q", actual)}},
				{Label: "Reason", Lines: []string{"The filter must match the location comments in the " + source + "."}},
				{Label: "Fix", Lines: []string{"Check attributes from the repository root and align .gitattributes with the PO format.",
					filterInspection(relPath, revision)}},
			},
		}}, CheckFailed
	}
	return nil, CheckPassed
}

var errUnmergedPO = errors.New("unmerged PO file")

var indexRecord = regexp.MustCompile("^(?:100644|100755|120000|160000) ([0-9a-f]{40}|[0-9a-f]{64}) ([0-3])$")

// readIndexedPo returns nil when the path has no resolved index entry.
func readIndexedPo(relPath string) ([]byte, error) {
	args := []string{"-C", repository.WorkDir()}
	out, err := exec.Command("git", append(args, "ls-files", "--stage", "-z", "--", ":(literal)"+relPath)...).Output()
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, errors.New("truncated git ls-files output")
	}
	// Validate the entire listing before passing an object name to Git.
	var stages [4]string
	for _, entry := range strings.Split(string(out[:len(out)-1]), "\x00") {
		tab := strings.IndexByte(entry, '\t')
		if tab < 0 || entry[tab+1:] != relPath {
			return nil, errors.New("unexpected git ls-files path")
		}
		fields := indexRecord.FindStringSubmatch(entry[:tab])
		if fields == nil {
			return nil, errors.New("invalid git ls-files record")
		}
		stage := fields[2][0] - '0'
		if stages[stage] != "" {
			return nil, errors.New("duplicate git ls-files stage")
		}
		stages[stage] = fields[1]
	}
	if stages[0] == "" {
		return nil, errUnmergedPO
	}
	if stages[1] != "" || stages[2] != "" || stages[3] != "" {
		return nil, errors.New("inconsistent git ls-files stages")
	}
	return exec.Command("git", append(args, "cat-file", "blob", stages[0])...).Output()
}
