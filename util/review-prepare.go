// Package util provides review data preparation utilities.
package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	log "github.com/sirupsen/logrus"
)

func PrepareReviewData(oldCommit, oldFile, newCommit, newFile, outputFile string, noHeader, useJSON, msgidOnly bool) error {
	target := &CompareTarget{OldCommit: oldCommit, OldFile: oldFile, NewCommit: newCommit, NewFile: newFile}
	oldCatalog, newCatalog, err := LoadCompareCatalogs(target)
	if err != nil {
		return err
	}
	out := extractReviewCatalog(oldCatalog, newCatalog, msgidOnly)
	if len(out.Entries) == 0 {
		return WriteFile(outputFile, nil)
	}
	if noHeader {
		out.HeaderComment = ""
		out.HeaderMeta = ""
	}

	if useJSON {
		return writeGettextJSONToPath(outputFile, out)
	}

	poData, err := GettextJSONToPoBytes(out, noHeader)
	if err != nil {
		return fmt.Errorf("failed to build PO: %w", err)
	}
	log.Infof("review data prepared: review-input=%s", outputFile)
	return WriteFile(outputFile, poData)
}

// LoadCompareCatalogs loads both endpoints. A Git revision may lack the
// catalog. A missing worktree path is accepted only if the other endpoint
// contains its committed catalog.
func LoadCompareCatalogs(target *CompareTarget) (*GettextJSON, *GettextJSON, error) {
	oldJ, oldErr := loadReviewCatalog(target.OldCommit, target.OldFile)
	newJ, newErr := loadReviewCatalog(target.NewCommit, target.NewFile)
	if oldErr != nil {
		if !errors.Is(oldErr, ErrFileNotInRevision) &&
			!(target.OldCommit == "" && target.NewCommit != "" && newErr == nil && missingCompareFile(target.OldFile, oldErr)) {
			return nil, nil, fmt.Errorf("load original review catalog: %w", oldErr)
		}
		oldJ = &GettextJSON{}
	}
	if newErr != nil {
		if !errors.Is(newErr, ErrFileNotInRevision) &&
			!(target.NewCommit == "" && target.OldCommit != "" && oldErr == nil && missingCompareFile(target.NewFile, newErr)) {
			return nil, nil, fmt.Errorf("load new review catalog: %w", newErr)
		}
		newJ = &GettextJSON{}
	}
	return oldJ, newJ, nil
}

func missingCompareFile(path string, err error) bool {
	if !errors.Is(err, os.ErrNotExist) {
		return false
	}
	_, err = os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

func extractReviewCatalog(oldJ, newJ *GettextJSON, msgidOnly bool) *GettextJSON {
	_, entries := CompareGettextEntries(oldJ, newJ, msgidOnly)
	if len(entries) == 0 {
		return &GettextJSON{Entries: []GettextEntry{}}
	}
	return &GettextJSON{HeaderComment: newJ.HeaderComment, HeaderMeta: newJ.HeaderMeta, Entries: entries}
}

func loadReviewCatalog(commit, file string) (*GettextJSON, error) {
	if commit != "" && filepath.IsAbs(file) {
		relative, err := GetRepoRelPath(file)
		if err != nil {
			return nil, err
		}
		file = relative
	}
	file = filepath.ToSlash(file)
	source := FileRevision{Revision: commit, File: file}
	defer source.Cleanup()
	path, err := source.GetFile()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadFileToGettextJSON(data, file)
}

func writeGettextJSONToPath(outputFile string, j *GettextJSON) error {
	if outputFile == "-" || outputFile == "" {
		return WriteGettextJSONToJSON(j, os.Stdout)
	}
	f, err := os.Create(outputFile)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer f.Close()
	return WriteGettextJSONToJSON(j, f)
}

func WriteFile(outputFile string, data []byte) error {
	if outputFile == "-" || outputFile == "" {
		if len(data) == 0 {
			return nil
		}
		_, err := os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(outputFile, data, 0644)
}

// WritePoEntries writes the review input PO file with header and review entries.
// When outputPath is "-" or "" and entries is empty, writes nothing (for new-entries command).
func WritePoEntries(outputPath string, header []string, entries []*GettextEntry) error {
	data := BuildPoContent(header, entries)
	return WriteFile(outputPath, data)
}
