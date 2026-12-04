package util

import (
	"strings"
	"testing"
)

func TestCommandPaths(t *testing.T) {
	for _, tc := range []struct{ src, dst, want, got string }{
		{"run 'git am --abort'", "执行「git amm --abort」", "am", "amm"},
		{"git worktree add <path>", "git worktree ajouter <chemin>", "add", "ajouter"},
		{"git worktree add", "git worktree", "add", ""},
		{"git am", "git", "am", ""},
		{"Run 'git remote set-head %s %s' or use\n    git config set remote.%s.followRemoteHEAD", "Kör ”git remote set-head %s %s” eller använd\n    git config set remote.%s.followRemoteHEAD", "", ""},
		{`use "git add" to track`, "추적하려면 \"git\nadd\"를 사용하십시오", "", ""},
		{`use "git add" to track`, "추적하려면 \"git\namm\"를 사용하십시오", "add", "amm"},
		{"git add\ngit am", "git\ngit am", "add", ""},
		{`Consider "git am --quit" or "git worktree add".`, "请考虑「git am --quit」或「git worktree」。", "add", ""},
		{`Consider "git am --quit" or "git worktree add".`, "请考虑「git am --quit」或「git worktree add」。", "", ""},
		{"use 'git am'", "使用『git』", "am", ""},
		{"git worktree add", "git worktree 'add'", "", ""},
		{"git worktree add", "git worktree 「add」", "", ""},
		{"try 'git am' or 'git rebase'", "try 'git rebase' or 'git xx'", "am", "xx"},
		{"git cat-file -e", "git catfile -e", "cat-file", "catfile"},
		{"git am and git worktree add", "git worktree add et git am", "", ""},
		{"add a worktree", "ajouter un arbre", "", ""},
		{"git worktree add and git worktree list", "git worktree x et git worktree y", "", ""},
		{"see /git am", "voir /git x", "", ""},
		{"git unknown", "git inconnu", "", ""},
		{"git worktree is useful", "git worktree reste utile", "", ""},
		{"'%s' already exists and is not a valid git repo", "'%s' existe déjà et n'est pas un dépôt git valide", "", ""},
		{"Expected git repo version <= %d, found %d", "期望 git 仓库版本 <= %d，却得到 %d", "", ""},
		{"Expected git repo version [", "期望 git 仓库版本 [", "", ""},
		{"The “current” git repo is empty.", "The “localized” git dépôt is empty.", "", ""},
		{"git diff header lacks filename information", "phần đầu diff cho git thiếu thông tin tên tập tin", "", ""},
		{"git write-tree failed to write a tree", "git write-tree가 트리를 쓰는데 실패했습니다", "", ""},
		{"git pull [<options>]", "git push [ОПЦИЯ…]", "pull", "push"},
		{"git refs exists <ref>", "git ref exists УКАЗАТЕЛ", "refs", "ref"},
		{"a valid git repo\n  git stash import <commit>", "un dépôt git valide\n  git bisect import ПОДАВАНЕ", "stash", "bisect"},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, commandPathFields(form), nil)
		if tc.want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.want || got[0].observed != tc.got {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}

func TestCommandPathLegacyFallback(t *testing.T) {
	for _, tc := range []struct{ source, target, expected, observed, legacy string }{
		{"run 'git cherry-pick --skip'", "run 'git am --skip'", "cherry-pick", "am", ""},
		{"run 'git cherry-pick --skip'", "run 'git reset'", "cherry-pick", "reset", "--skip"},
		{"run 'git revert --skip'", "run 'git cherry-pick --skip'", "revert", "cherry-pick", ""},
		{"git verify-tag [-v | --verbose] [--format=<format>] <tag>...", "git verify-tag [-v | --verbose] [--format=<format] <tagg>...", "", "", "--format=<...>..."},
	} {
		form := typoForm{locale: "sv", source: tc.source, target: tc.target}
		var expected, observed, legacy string
		for _, f := range evaluateTypoForm(form, false, commandPathFields) {
			switch f.rule {
			case "git command":
				expected += f.expected
				observed += f.observed
			case "keep-word":
				legacy += f.word()
			}
			if f.reviewOverlap {
				t.Errorf("%q: unresolved overlap for %q", tc.source, f.word())
			}
		}
		if expected != tc.expected || observed != tc.observed || legacy != tc.legacy {
			t.Errorf("%q: got command %q -> %q, legacy %q", tc.source, expected, observed, legacy)
		}
	}
}

func TestDefaultCommandPathCheck(t *testing.T) {
	const source = "Run 'git worktree add --orphan'."
	if msgs, ok := checkTyposInPoEntry("zh_TW", source, "執行「git worktree add --orphan」。"); !ok {
		t.Fatalf("valid translation: %v", msgs)
	}
	msgs, ok := checkTyposInPoEntry("zh_TW", source, "執行「git worktree ajouter --orphan」。")
	if ok || !strings.Contains(strings.Join(msgs, "\n"), `git worktree action: expected "add", found "ajouter"`) {
		t.Fatalf("missed action substitution: %v", msgs)
	}
}
