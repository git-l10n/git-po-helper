package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func checkBoundReviewSources(context *ReviewContext, root string, env []string, pot string) (*ReviewChecks, error) {
	oldCatalog, err := loadBoundReviewSource(root, env, context.OldFile, context.BaseCommit, context.OldSourceDigest)
	if err != nil {
		return nil, fmt.Errorf("load original review source: %w", err)
	}
	revision := context.HeadCommit
	if context.NewRevision == "" {
		revision = ""
	}
	newCatalog, err := loadBoundReviewSource(root, env, context.NewFile, revision, context.NewSourceDigest)
	if err != nil {
		return nil, fmt.Errorf("load new review source: %w", err)
	}
	digest, err := reviewCatalogDigest(extractReviewCatalog(oldCatalog, newCatalog, false))
	if err != nil {
		return nil, err
	}
	if digest != context.InputDigest {
		return nil, fmt.Errorf("saved sources do not reproduce the review input")
	}
	return checkReviewCatalogs(oldCatalog, newCatalog, pot), nil
}

func loadBoundReviewSource(root string, env []string, file, revision, digest string) (*GettextJSON, error) {
	path := filepath.FromSlash(file)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	} else if revision == "" {
		// Two-file comparisons may have captured absolute paths through a
		// worktree alias, such as /var on macOS.
		if physical, err := filepath.EvalSymlinks(path); err == nil {
			path = physical
		}
	}
	relative, err := reportSourceRelativePath(root, path)
	if err != nil {
		return nil, err
	}
	if revision != "" {
		// Distinguish a missing catalog at an available commit from an
		// unavailable commit in this worktree.
		repoPath := filepath.ToSlash(relative)
		entry, err := reviewArtifactGit(root, env, "--literal-pathspecs", "ls-tree", "-r", "-z", revision, "--", repoPath)
		if err != nil {
			return nil, fmt.Errorf("cannot read %q at %s: %w", file, revision, err)
		}
		if len(entry) == 0 {
			return &GettextJSON{}, nil
		}
		data, err := reviewArtifactGit(root, env, "cat-file", "blob", revision+":"+repoPath)
		if err != nil {
			return nil, fmt.Errorf("cannot read %q at %s: %w", file, revision, err)
		}
		return LoadFileToGettextJSON(data, file)
	}

	physical, err := filepath.EvalSymlinks(path)
	if err != nil {
		if digest == ReviewSourceMissing && errors.Is(err, os.ErrNotExist) && missingCompareFile(path, err) {
			return &GettextJSON{}, nil
		}
		return nil, err
	}
	if _, err := reportSourceRelativePath(root, physical); err != nil {
		return nil, err
	}
	data, err := readReviewInput(physical)
	if err != nil {
		return nil, err
	}
	if reviewDigest(data) != digest {
		return nil, fmt.Errorf("worktree source %q no longer matches the review", file)
	}
	return LoadFileToGettextJSON(data, file)
}

func reportSourceRelativePath(root, path string) (string, error) {
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("review source %q is outside the artifact worktree", path)
	}
	return relative, nil
}
