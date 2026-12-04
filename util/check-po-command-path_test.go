package util

import "testing"

func TestCommandPaths(t *testing.T) {
	for _, tc := range []struct{ src, dst, want, got string }{
		{"run 'git am --abort'", "执行「git amm --abort」", "am", "amm"},
		{"git worktree add <path>", "git worktree ajouter <chemin>", "add", "ajouter"},
		{"git worktree add", "git worktree", "add", ""},
		{"git am", "git", "am", ""},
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
