//go:build typo_rebase
// +build typo_rebase

package util

import "testing"

func TestRebaseFields(t *testing.T) {
	const pick = "p, pick <commit> = use commit"
	const drop = "d, drop <commit> = remove commit"
	for _, tc := range []struct {
		src, dst, want, observed string
	}{
		{pick, " p, pick ПОДАВАНЕ — прилагане на подаването", "", ""},
		{pick, "p，pick <提交> = 选取提交", "", ""},
		{pick, "p, choisir <commit> = pick", "pick", "choisir"},
		{pick, "п, pick <提交> = 使用提交", "p", "п"},
		{pick, ", pick <commit> = utiliser le commit", "p", ""},
		{pick, ", pick <commit> = utiliser\n, pick <commit> = choisir", "", ""},
		{pick, "p, <提交> = 使用提交", "pick", ""},
		{pick, "p, 'pick' <提交> = 使用提交", "", ""},
		{pick + "\n" + drop, drop + "\n" + pick, "", ""},
		{pick + "\n" + drop, drop + "\np, pic <提交> = 选择", "pick", "pic"},
		{"m, merge [-C <commit>] <label>\n    create a merge commit", "m, 合并 <标签>\n   创建提交", "merge", "合并"},
		{"p, pick a card", "p, choisir une carte", "", ""},
		{"pick <commit> for example", "choisir un commit", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, rebaseFields(form), nil)
		if tc.want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.want || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}
