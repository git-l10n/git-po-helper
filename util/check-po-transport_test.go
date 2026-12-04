package util

import "testing"

func TestTransportInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("ga", "--depth is ignored in local clones; use file:// instead.",
		"--depth déantar neamhaird de i gclóin áitiúla; bain úsáid as comhad:// ina ionad.")
	if len(msgs) != 4 || msgs[0] != `transport: expected "file://", found "comhad://"` {
		t.Fatalf("expected a diagnostic for the translated scheme: %q", msgs)
	}
}

func TestTransportFields(t *testing.T) {
	for _, tc := range []struct{ src, dst, expected, observed string }{
		{"newline is forbidden in git:// hosts and repo paths", "禁止在 gitx:// 主机和仓库路径中换行", "git://", "gitx://"},
		{"git clone git://example.org/repo", "git clone ssh://示例/仓库", "git://", "ssh://"},
		{"git://one/repo or ssh://two/project", "ssh://two/project puis git://one/repo", "", ""},
		{"git://one/repo or ssh://two/project", "ssh://deux/projet puis git://un/dépôt", "", ""},
		{"git://<host>/<path>", "git://<hôte>/<chemin>", "", ""},
		{"use file:// instead", "改用 file:/", "file://", "file:/"},
		{"use git:// instead", "改用其他协议", "git://", ""},
		{"use git:// or file://", "使用 file:// 或 git://", "", ""},
		{"see https://example.org for git://", "参见 https://例子", "git://", ""},
		{"see https://example.org", "见 http://其他站点", "", ""},
		{"see example.org/foo.git", "见 例子.测试/foo.git", "", ""},
		{"use git:// or file://", "使用 aaa:// 或 bbb://", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, transportFields(form), nil)
		if tc.expected == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.expected || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}

func TestTransportSchemeSwap(t *testing.T) {
	form := typoForm{
		source: "git clone git://one/repo or git clone ssh://two/project",
		target: "git clone ssh://one/repo ou git clone git://two/project",
	}
	got := compareTypoFields(form, transportFields(form), nil)
	if len(got) != 2 || got[0].expected != "git://" || got[0].observed != "ssh://" ||
		got[1].expected != "ssh://" || got[1].observed != "git://" {
		t.Fatalf("swapped schemes: %+v", got)
	}
}
