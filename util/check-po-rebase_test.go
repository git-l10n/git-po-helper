package util

import "testing"

func TestRebaseInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("ga", "p, pick <commit> = use commit", "p, pioc <commit>= úsáid tiomantas")
	if len(msgs) != 4 || msgs[0] != `rebase-action: expected "pick", found "pioc"` {
		t.Fatalf("expected the translated rebase instruction: %q", msgs)
	}
}

func TestRebaseFields(t *testing.T) {
	const pick = "p, pick <commit> = use commit"
	const drop = "d, drop <commit> = remove commit"
	const merge = "m, merge [-C <commit> | -c <commit>] <label> [# <oneline>]\n    create a merge commit"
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
		{pick + "\n" + merge, pick + "\n<oneline>m, cumaisc [-C <commit>| -c<commit>] <label>[#]", "merge", "cumaisc"},
		{merge, "<oneline> m, cumaisc [-C <commit>] <label>", "merge", "cumaisc"},
		{merge, "<unrelated>\tm, explanation in prose", "", ""},
		{pick + "\n" + merge, pick + "\n<oneline>m, merge [-C <commit>]", "", ""},
		{pick + "\n" + merge, pick + "\n<unrelated>m, explanation in prose", "", ""},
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
