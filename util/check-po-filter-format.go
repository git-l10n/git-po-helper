package util

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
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
func checkPoFilterFormat(fr *FileRevision, po *GettextPO) []string {
	if !repository.Opened() {
		return []string{"cannot check PO location format: not in a Git repository"}
	}

	path := fr.File
	if fr.Revision == "" {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return []string{err.Error()}
		}
	}
	displayPath, relPath, err := poFilterAttrRelPath(fr.Revision, fr.File, path)
	if err != nil {
		return []string{err.Error()}
	}

	if fr.Revision == "" {
		data, err := readIndexedPo(relPath)
		if err != nil {
			return []string{fmt.Sprintf("cannot read Git index content for %s: %v", displayPath, err)}
		}
		if data == nil {
			return []string{fmt.Sprintf("No stage-0 index entry for %s. Stage the file or resolve the conflict before checking its location comments.", displayPath)}
		}
		po, err = ParsePoEntries(data)
		if err != nil {
			return []string{fmt.Sprintf("cannot parse Git index content for %s: %v", displayPath, err)}
		}
	}

	expected, diagnostic := classifyPoLocations(po)
	if diagnostic != "" {
		return []string{diagnostic}
	}
	actual, err := getGitFilterAttribute(relPath, fr.Revision)
	if err != nil {
		return []string{err.Error()}
	}
	if actual != expected {
		return []string{fmt.Sprintf("Git filter mismatch for %s: expected %q, found %q. Configure the matching filter in .gitattributes.", displayPath, expected, actual)}
	}
	return nil
}

// readIndexedPo returns nil when the path has no resolved index entry.
func readIndexedPo(relPath string) ([]byte, error) {
	args := []string{"-C", repository.WorkDir()}
	out, err := exec.Command("git", append(args, "ls-files", "--stage", "-z", "--", ":(literal)"+relPath)...).Output()
	if err != nil {
		return nil, err
	}
	for _, entry := range strings.Split(string(out), "\x00") {
		tab := strings.IndexByte(entry, '\t')
		if tab < 0 || entry[tab+1:] != relPath {
			continue
		}
		fields := strings.Fields(entry[:tab])
		if len(fields) == 3 && fields[2] == "0" {
			return exec.Command("git", append(args, "cat-file", "blob", fields[1])...).Output()
		}
	}
	return nil, nil
}
