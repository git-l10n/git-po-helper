package util

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
)

// gitReviewContext freezes the Git endpoints for a review and returns a copy
// of the comparison target that uses those endpoints. A worktree target
// keeps NewCommit empty while its context records the HEAD used for metadata.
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
		State: ReviewContextPreparing, OldFile: oldFile, NewFile: newFile,
		OldRevision: target.OldCommit, NewRevision: target.NewCommit,
		BaseCommit: base, HeadCommit: head, Commits: commits,
	}
	if target.NewCommit == "" {
		context.NewSourceDigest, err = readReviewSourceDigest(fixed.NewFile)
		if err != nil {
			return nil, nil, err
		}
		headDigest, err := reviewRevisionSourceDigest(head, newFile)
		if err != nil {
			return nil, nil, err
		}
		changed := context.NewSourceDigest != headDigest
		context.UncommittedChanges = &changed
	}
	return &fixed, context, nil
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
	return reviewSourceDigest([]byte(data)), nil
}

func reviewGit(args ...string) (string, error) {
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
