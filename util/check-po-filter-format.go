package util

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
)

// poFilterIsNoLineNumberStyle reports whether a filter driver name should follow the
// gettext-no-line-number policy (file-only #: refs).
// Matching is by substring so custom driver names like "acme-gettext-no-line-number" still work.
func poFilterIsNoLineNumberStyle(filterName string) bool {
	return strings.Contains(strings.ToLower(filterName), "no-line-number")
}

// getGitFilterAttribute returns the effective driver and whether it was missing.
func getGitFilterAttribute(relPath, attrSourceCommit, injectedFilter string) (string, bool, error) {
	attrSourceCommit = strings.TrimSpace(attrSourceCommit)
	filterValue := strings.TrimSpace(injectedFilter)
	if filterValue == "" {
		var checkAttrArgs []string
		if repository.IsBare() {
			checkAttrArgs = []string{"check-attr"}
		} else {
			workDir := repository.WorkDir()
			checkAttrArgs = []string{"-C", workDir, "check-attr"}
		}
		if attrSourceCommit != "" {
			checkAttrArgs = append(checkAttrArgs, "--source="+attrSourceCommit)
		} else {
			checkAttrArgs = append(checkAttrArgs, "--cached")
		}
		checkAttrArgs = append(checkAttrArgs, "-z", "filter", "--", relPath)
		cmd := exec.Command("git", checkAttrArgs...)
		cmd.Stderr = nil
		out, err := cmd.Output()
		if err != nil {
			return "", false, fmt.Errorf("git check-attr failed for %s: %w", relPath, err)
		}
		parts := strings.Split(string(out), "\x00")
		if len(parts) != 4 || parts[0] != relPath || parts[1] != "filter" {
			return "", false, fmt.Errorf("unexpected git check-attr output: %q", out)
		}
		filterValue = strings.TrimSpace(parts[2])
	}
	switch filterValue {
	case "", "unspecified", "unset", "set":
		return "gettext-no-location", true, nil
	default:
		return filterValue, false, nil
	}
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

// checkPoFilterFormat checks location comments in the index or the selected
// commit. Warnings about missing attributes or unstaged files are separate
// from policy violations.
func checkPoFilterFormat(fr *FileRevision, filterAttribute string) (errs []string, ok bool, warnings []string) {
	if fr == nil {
		return []string{"internal error: nil FileRevision for filter check"}, false, nil
	}
	if !repository.Opened() {
		return []string{"Not in a git repository. Skipping filter attribute check for file locations."}, true, nil
	}

	path := fr.File
	if strings.TrimSpace(fr.Revision) == "" {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return []string{err.Error()}, false, nil
		}
	}
	displayPath, relPath, err := poFilterAttrRelPath(fr.Revision, fr.File, path)
	if err != nil {
		return []string{err.Error()}, false, nil
	}

	effectiveFilter, missing, err := getGitFilterAttribute(relPath, fr.Revision, filterAttribute)
	if err != nil {
		return []string{err.Error()}, false, nil
	}
	if missing {
		warnings = append(warnings, fmt.Sprintf("No Git `filter` attribute is set for %s. Configure gettext-no-location or gettext-no-line-number in .gitattributes. Using gettext-no-location.", displayPath))
	}

	var poData []byte
	if strings.TrimSpace(fr.Revision) == "" {
		poData, err = readIndexedPo(relPath)
		if err == nil && poData == nil {
			warnings = append(warnings, fmt.Sprintf("No stage-0 index entry for %s. Run git add before checking its location comments.", displayPath))
			return nil, true, warnings
		}
	} else {
		var contentPath string
		contentPath, err = fr.GetFile()
		if err == nil {
			poData, err = os.ReadFile(contentPath)
		}
	}
	if err != nil {
		return []string{fmt.Sprintf("cannot read Git content for %s: %s", displayPath, err)}, false, warnings
	}
	po, err := ParsePoEntries(poData)
	if err != nil {
		return []string{fmt.Sprintf("cannot parse Git content for %s: %s", displayPath, err)}, false, warnings
	}
	if poFilterIsNoLineNumberStyle(effectiveFilter) {
		errs, ok = checkPoLocationCommentsNoLineNumbers(po)
	} else {
		errs, ok = checkPoLocationCommentsAbsent(po)
	}
	return errs, ok, warnings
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
