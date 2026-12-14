// Package util provides review data preparation utilities.
package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/git-l10n/git-po-helper/repository"
	log "github.com/sirupsen/logrus"
)

func PrepareReviewData(oldCommit, oldFile, newCommit, newFile, outputFile string, noHeader, useJSON, msgidOnly bool) error {
	out, err := extractReviewCatalog(oldCommit, oldFile, newCommit, newFile, msgidOnly)
	if err != nil {
		return err
	}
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

func extractReviewCatalog(oldCommit, oldFile, newCommit, newFile string, msgidOnly bool) (*GettextJSON, error) {
	oldJ, err := loadReviewCatalog(oldCommit, oldFile)
	if err != nil {
		return nil, fmt.Errorf("load original review catalog: %w", err)
	}
	newJ, err := loadReviewCatalog(newCommit, newFile)
	if err != nil {
		return nil, fmt.Errorf("load new review catalog: %w", err)
	}
	_, entries := CompareGettextEntries(oldJ, newJ, msgidOnly)
	if len(entries) == 0 {
		return &GettextJSON{Entries: []GettextEntry{}}, nil
	}
	return &GettextJSON{HeaderComment: newJ.HeaderComment, HeaderMeta: newJ.HeaderMeta, Entries: entries}, nil
}

func loadReviewCatalog(commit, file string) (*GettextJSON, error) {
	if commit != "" {
		repository.AssertRepositoryNotNil()
		if filepath.IsAbs(file) {
			relative, err := filepath.Rel(repository.WorkDir(), file)
			if err != nil {
				return nil, fmt.Errorf("convert review catalog path to relative: %w", err)
			}
			file = relative
		}
	}
	file = filepath.ToSlash(file)
	source := FileRevision{Revision: commit, File: file}
	defer source.Cleanup()
	path, err := source.GetFile()
	if errors.Is(err, ErrFileNotInRevision) {
		log.Infof("file %s not found in commit %s, using empty catalog", file, commit)
		return &GettextJSON{}, nil
	}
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
