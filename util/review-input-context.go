package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// PrepareReviewInputWithContext extracts review entries to output like
// PrepareReviewData and maintains the context at contextPath.
//
// useJSON selects the output format. The Git endpoints are
// fixed before extraction, and the context is bound to the extracted input.
// Repeating the request resumes preparation or validates an existing binding.
// Callers should pass a target whose files are named explicitly.
func PrepareReviewInputWithContext(target *CompareTarget, output, contextPath string, useJSON bool) error {
	absOutput, err := filepath.Abs(output)
	if err != nil {
		return fmt.Errorf("cannot resolve %q: %w", output, err)
	}
	contextPath, err = filepath.Abs(contextPath)
	if err != nil {
		return err
	}
	if absOutput == contextPath {
		return fmt.Errorf("review input and context require distinct paths")
	}
	fixed := *target
	for _, file := range []*string{&fixed.OldFile, &fixed.NewFile} {
		if *file != "" && !filepath.IsAbs(*file) {
			if *file, err = filepath.Abs(*file); err != nil {
				return fmt.Errorf("cannot resolve %q: %w", *file, err)
			}
		}
	}

	ps := ReviewPathSet{BaseDir: filepath.Dir(absOutput), ContextJSON: contextPath}
	format := "po"
	if useJSON {
		format = "json"
	}
	prep, err := prepareReviewInput(&fixed, ps, absOutput, format)
	if err != nil {
		return err
	}
	if prep.context == nil {
		return reviewArtifactError(ps, fmt.Errorf("%s exists without a review context", filepath.Base(absOutput)))
	}
	if prep.context.State == ReviewContextPreparing {
		if _, err := os.Lstat(absOutput); !errors.Is(err, os.ErrNotExist) {
			if err == nil {
				err = fmt.Errorf("review input %q appeared during preparation", absOutput)
			}
			return err
		}
		src := prep.target
		if err := PrepareReviewData(src.OldCommit, src.OldFile, src.NewCommit, src.NewFile, absOutput, false, useJSON, false); err != nil {
			return fmt.Errorf("failed to prepare review data: %w", err)
		}
	}
	return prep.finish()
}
