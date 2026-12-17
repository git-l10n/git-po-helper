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

// checkPoFilterFormat checks the stored PO against the attribute from the same
// Git snapshot. Commit callers supply the PO they have already parsed.
func checkPoFilterFormat(fr *FileRevision, po *GettextPO) ([]string, CheckResult) {
	return checkPoFilterSnapshot(fr, po, nil)
}

func checkPoFilterSnapshot(fr *FileRevision, po *GettextPO, malformed []byte) ([]string, CheckResult) {
	if !repository.Opened() {
		return []string{"cannot check PO location format: not in a Git repository"}, CheckError
	}

	path := fr.File
	if fr.Revision == "" {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return []string{err.Error()}, CheckError
		}
	}
	displayPath, relPath, err := poFilterAttrRelPath(fr.Revision, fr.File, path)
	if err != nil {
		return []string{err.Error()}, CheckError
	}

	if fr.Revision == "" {
		data, err := readIndexedPo(relPath)
		if err != nil {
			return []string{fmt.Sprintf("cannot read Git index content for %s: %v", displayPath, err)}, CheckError
		}
		if data == nil {
			return []string{fmt.Sprintf("No stage-0 index entry for %s. Stage the file or resolve the conflict before checking its location comments.", displayPath)}, CheckError
		}
		if malformed != nil && bytes.Equal(data, malformed) {
			// The same syntax violation was already reported by msgfmt.
			return nil, CheckPassed
		}
		po, err = parsePotEntries(data)
		if err != nil {
			return []string{fmt.Sprintf("cannot parse Git index content for %s: %v", displayPath, err)}, CheckError
		}
		if len(po.Entries) == 0 && !startsWithPoHeader(strings.Split(string(data), "\n")) {
			return []string{fmt.Sprintf("no catalog data in Git index for %s", displayPath)}, CheckError
		}
	}

	expected, diagnostic := classifyPoLocations(po)
	if diagnostic != "" {
		return []string{diagnostic}, CheckFailed
	}
	actual, err := getGitFilterAttribute(relPath, fr.Revision)
	if err != nil {
		return []string{err.Error()}, CheckError
	}
	if actual != expected {
		return []string{fmt.Sprintf("Git filter mismatch for %s: expected %q, found %q. Configure the matching filter in .gitattributes.", displayPath, expected, actual)}, CheckFailed
	}
	return nil, CheckPassed
}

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
		return nil, nil
	}
	if stages[1] != "" || stages[2] != "" || stages[3] != "" {
		return nil, errors.New("inconsistent git ls-files stages")
	}
	return exec.Command("git", append(args, "cat-file", "blob", stages[0])...).Output()
}
