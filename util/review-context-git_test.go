package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/repository"
)

func TestGitReviewContext(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { repository.OpenRepository(".") })
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = gitTestEnv()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init")
	git("symbolic-ref", "HEAD", "refs/heads/main")
	git("config", "user.name", "Review Test")
	git("config", "user.email", "review@example.com")
	git("config", "commit.gpgSign", "false")
	repository.OpenRepository(dir)
	file := filepath.Join(dir, "xx.po")
	commit := func(path, data, subject string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		git("add", path)
		git("commit", "-m", subject)
		return git("rev-parse", "HEAD")
	}
	root := commit(file, "one", "initial")
	git("tag", "baseline")
	other := filepath.Join(dir, "other")
	unrelated := commit(other, "main", "other file only")
	main := commit(file, "two", "target change")
	git("tag", "tip")
	git("checkout", "-b", "side", "baseline")
	side := commit(filepath.Join(dir, "side"), "side", "side file only")
	git("checkout", "main")
	git("merge", "--no-ff", "-m", "merge without target changes", "side")
	unchangedMerge := git("rev-parse", "HEAD")
	git("checkout", "side")
	sideTarget := commit(file, "three", "side target change")
	git("checkout", "main")
	git("merge", "--no-ff", "-X", "theirs", "-m", "merge with target changes", "side")
	changedMerge := git("rev-parse", "HEAD")

	cases := []struct {
		name, revisionRange, commit, since   string
		base, head, oldRevision, newRevision string
		commits                              []ReviewCommit
	}{
		{name: "default", base: changedMerge, head: changedMerge, oldRevision: "HEAD"},
		{name: "commit flag", commit: "tip", base: unrelated, head: main, oldRevision: "tip^", newRevision: "tip", commits: []ReviewCommit{{main, "target change"}}},
		{name: "single revision", revisionRange: "tip", base: unrelated, head: main, oldRevision: "tip~", newRevision: "tip", commits: []ReviewCommit{{main, "target change"}}},
		{name: "explicit first parent", revisionRange: "tip~1..tip", base: unrelated, head: main, oldRevision: "tip~1", newRevision: "tip", commits: []ReviewCommit{{main, "target change"}}},
		{name: "merge commit flag", commit: "HEAD", base: unchangedMerge, head: changedMerge, oldRevision: "HEAD^", newRevision: "HEAD", commits: []ReviewCommit{{changedMerge, "merge with target changes"}}},
		{name: "merge single revision", revisionRange: "HEAD", base: unchangedMerge, head: changedMerge, oldRevision: "HEAD~", newRevision: "HEAD", commits: []ReviewCommit{{changedMerge, "merge with target changes"}}},
		{name: "merge first parent range", revisionRange: unchangedMerge + "..HEAD", base: unchangedMerge, head: changedMerge, oldRevision: unchangedMerge, newRevision: "HEAD", commits: []ReviewCommit{{changedMerge, "merge with target changes"}}},
		{name: "merge without change", commit: unchangedMerge, base: main, head: unchangedMerge, oldRevision: unchangedMerge + "^", newRevision: unchangedMerge},
		{name: "range", revisionRange: "baseline..tip", base: root, head: main, oldRevision: "baseline", newRevision: "tip", commits: []ReviewCommit{{main, "target change"}}},
		{name: "since", since: unchangedMerge, base: unchangedMerge, head: changedMerge, oldRevision: unchangedMerge, commits: []ReviewCommit{{sideTarget, "side target change"}}},
		{name: "diverged", revisionRange: "tip.." + sideTarget, base: main, head: sideTarget, oldRevision: "tip", newRevision: sideTarget, commits: []ReviewCommit{{sideTarget, "side target change"}}},
		{name: "non-first parent", revisionRange: "side..HEAD", base: sideTarget, head: changedMerge, oldRevision: "side", newRevision: "HEAD"},
		{name: "other file only", commit: side, base: root, head: side, oldRevision: side + "^", newRevision: side},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, err := ResolveRevisionsAndFiles(tc.revisionRange, tc.commit, tc.since, []string{file})
			if err != nil {
				t.Fatal(err)
			}
			fixed, context, err := gitReviewContext(target)
			if err != nil {
				t.Fatal(err)
			}
			want := &ReviewContext{State: ReviewContextPreparing, OldFile: "xx.po", NewFile: "xx.po", OldRevision: tc.oldRevision, NewRevision: tc.newRevision, BaseCommit: tc.base, HeadCommit: tc.head, Commits: tc.commits}
			if !reflect.DeepEqual(context, want) {
				t.Fatalf("got %+v, want %+v", context, want)
			}
			newCommit := ""
			if tc.newRevision != "" {
				newCommit = tc.head
			}
			if fixed.OldCommit != tc.base || fixed.NewCommit != newCommit || fixed.OldFile != file || fixed.NewFile != file {
				t.Fatalf("unexpected frozen target: %+v", fixed)
			}
			if target.OldCommit != tc.oldRevision || target.NewCommit != tc.newRevision {
				t.Fatalf("original target was modified: %+v", target)
			}
		})
	}
	target := &CompareTarget{OldCommit: "tip^", NewCommit: "tip", OldFile: file, NewFile: file}
	fixed, _, err := gitReviewContext(target)
	if err != nil {
		t.Fatal(err)
	}
	git("tag", "-f", "tip", "HEAD")
	if fixed.NewCommit != main || fixed.OldCommit != unrelated {
		t.Fatalf("moving tag changed fixed target: %+v", fixed)
	}
	for _, revision := range []string{"no-such-revision", "baseline^"} {
		_, _, err := gitReviewContext(&CompareTarget{OldCommit: revision, OldFile: file, NewFile: file})
		if err == nil || !strings.Contains(err.Error(), revision) {
			t.Fatalf("gitReviewContext(%q) error = %v", revision, err)
		}
	}
	for _, name := range []string{" xx.po", "xx.po ", "..xx.po"} {
		t.Run(name, func(t *testing.T) {
			head := commit(filepath.Join(dir, name), "translation", "add exact path")
			target := &CompareTarget{OldCommit: head + "^", NewCommit: head, OldFile: name, NewFile: name}
			_, context, err := gitReviewContext(target)
			if err != nil {
				t.Fatal(err)
			}
			if context.OldFile != name || context.NewFile != name ||
				!reflect.DeepEqual(context.Commits, []ReviewCommit{{head, "add exact path"}}) {
				t.Fatalf("unexpected context for %q: %+v", name, context)
			}
		})
	}
}
