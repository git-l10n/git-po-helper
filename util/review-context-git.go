package util

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
)

// gitReviewContext freezes the Git endpoints and records the HEAD used
// to describe the working file when one endpoint is in the worktree.
func gitReviewContext(target *CompareTarget) (*CompareTarget, *ReviewContext, error) {
	if err := repository.RequireOpened(); err != nil {
		return nil, nil, fmt.Errorf("review context requires a repository: %w", err)
	}
	fixed := *target
	oldFile, err := GetRepoRelPath(target.OldFile)
	if err != nil {
		return nil, nil, err
	}
	newFile, err := GetRepoRelPath(target.NewFile)
	if err != nil {
		return nil, nil, err
	}
	if target.OldCommit == "" {
		return worktreeToCommitReviewContext(target, oldFile, newFile)
	}
	base, err := resolveReviewCommit(target.OldCommit)
	if err != nil {
		return nil, nil, err
	}
	head := base
	if target.NewCommit != "" {
		head, err = resolveReviewCommit(target.NewCommit)
		fixed.NewCommit = head
	} else if target.OldCommit != "HEAD" {
		head, err = resolveReviewCommit("HEAD")
	}
	if err != nil {
		return nil, nil, err
	}
	fixed.OldCommit = base

	commits, err := reviewCommits(base, head, newFile, fixed.NewCommit != "")
	if err != nil {
		return nil, nil, err
	}
	context := &ReviewContext{
		OldFile: oldFile, NewFile: newFile,
		OldRevision: target.OldCommit, NewRevision: target.NewCommit,
		BaseCommit: base, HeadCommit: head, Commits: commits,
	}
	if target.NewCommit == "" {
		context.NewSourceDigest, context.UncommittedChanges, err = reviewWorktreeSource(fixed.NewFile, newFile, head)
		if err != nil {
			return nil, nil, err
		}
	}
	return &fixed, context, nil
}

func worktreeToCommitReviewContext(target *CompareTarget, oldFile, newFile string) (*CompareTarget, *ReviewContext, error) {
	head, err := resolveReviewCommit(target.NewCommit)
	if err != nil {
		return nil, nil, err
	}
	worktreeHead := head
	if target.NewCommit != "HEAD" {
		worktreeHead, err = resolveReviewCommit("HEAD")
		if err != nil {
			return nil, nil, err
		}
	}
	digest, changed, err := reviewWorktreeSource(target.OldFile, oldFile, worktreeHead)
	if err != nil {
		return nil, nil, err
	}
	commits, err := reviewCommits(worktreeHead, head, newFile, false)
	if err != nil {
		return nil, nil, err
	}
	fixed := *target
	fixed.NewCommit = head
	return &fixed, &ReviewContext{
		OldFile: oldFile, NewFile: newFile, NewRevision: target.NewCommit,
		WorktreeHeadCommit: worktreeHead, HeadCommit: head, Commits: commits,
		OldSourceDigest: digest, UncommittedChanges: changed,
	}, nil
}

func reviewWorktreeSource(path, repoPath, head string) (string, *bool, error) {
	digest, err := readReviewSourceDigest(path)
	if err != nil {
		return "", nil, err
	}
	headDigest, err := reviewRevisionSourceDigest(head, repoPath)
	if err != nil {
		return "", nil, err
	}
	changed := digest != headDigest
	return digest, &changed, nil
}

func reviewRevisionSourceDigest(revision, file string) (string, error) {
	entry, err := reviewGit("--literal-pathspecs", "ls-tree", "-z", revision, "--", file)
	if err != nil {
		return "", err
	}
	if entry == "" {
		return ReviewSourceMissing, nil
	}
	data, err := reviewGit("cat-file", "blob", revision+":"+file)
	if err != nil {
		return "", err
	}
	return reviewDigest([]byte(data)), nil
}

func reviewGit(args ...string) (string, error) {
	if err := repository.RequireOpened(); err != nil {
		return "", err
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = repository.WorkDir()
	output, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(output), nil
}

func resolveReviewCommit(revision string) (string, error) {
	output, err := reviewGit("rev-parse", "--verify", "--end-of-options", revision+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve review revision %q: %w", revision, err)
	}
	return strings.TrimSpace(output), nil
}

func reviewCommits(base, head, file string, compareCommits bool) ([]ReviewCommit, error) {
	revisions := []string{base + ".." + head, "--", file}
	if compareCommits {
		parents, err := reviewGit("show", "-s", "--no-notes", "--no-show-signature", "--format=%P", head)
		if err != nil {
			return nil, err
		}
		ids := strings.Fields(parents)
		if len(ids) != 0 && ids[0] == base {
			changed, err := reviewGit("--literal-pathspecs", "diff-tree", "-r", "--name-only", base, head, "--", file)
			if err != nil || changed == "" {
				return nil, err
			}
			revisions = []string{"-n", "1", head, "--"}
		}
	}
	output, err := reviewGit(append([]string{"--literal-pathspecs", "log",
		"--no-notes", "--no-show-signature", "--format=%H%x09%s"}, revisions...)...)
	if err != nil {
		return nil, err
	}
	var commits []ReviewCommit
	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 2)
		if len(fields) != 2 || !reviewCommitPattern.MatchString(fields[0]) {
			return nil, fmt.Errorf("invalid review commit record %q", line)
		}
		commits = append(commits, ReviewCommit{Hash: fields[0], Subject: fields[1]})
	}
	return commits, nil
}
