package util

import "testing"

func TestPathspecInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("tr", "git restore --source=HEAD :/", "git restore --source=HEAD")
	if len(msgs) != 4 || msgs[0] != `pathspec: expected ":/", found ""` {
		t.Fatalf("expected one diagnostic for the missing root selector: %q", msgs)
	}
}

func TestPathspecFields(t *testing.T) {
	const magic = "invalid parameter for pathspec magic 'prefix'"
	for _, tc := range []struct{ src, dst, expected, observed string }{
		{"retry with 'git restore --source=HEAD :/'", "再试「git restore --source=HEAD /」", ":/", "/"},
		{"run 'git restore --staged :/'", "изпълнете:\n    git restore --staged :/\n", "", ""},
		{"run 'git restore --staged :/'", "运行「git restore --staged」", ":/", ""},
		{"git restore :/", "git restore :/subdir", ":/", ":/subdir"},
		{"git restore :/subdir", "git restore /subdir", "", ""},
		{"'git restore --staged :/' or 'git restore :/'", "'git restore :/' 或 'git restore --staged .'", ":/", "."},
		{"visit git://example.org", "访问 git://exemple.org", "", ""},
		{magic, "неправилен параметър за опцията „prefix“", "", ""},
		{magic, "无效的路径规格魔法「前缀」", "prefix", "前缀"},
		{magic, "路徑規格包含無效的神奇前綴", "prefix", ""},
		{magic, "路徑規格的prefix參數無效", "", ""},
		{magic, "invalid parameter for pathspec magic prefixes", "prefix", ""},
		{magic, "invalid parameter for pathspec magic my_prefix", "prefix", ""},
		{magic, "「路徑規格」的prefix參數無效", "", ""},
		{magic, "paramètre incorrect pour « préfixe »", "prefix", "préfixe"},
		{magic, "paramètre incorrect pour la magie « pathspec » prefix", "", ""},
		{magic, "paramètre préfixé pour « préfixe » (prefixes)", "prefix", "préfixe"},
		{magic, "选项「甲」或「乙」", "", ""},
		{"remove the 'prefix' before retrying", "请删除“前缀”", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, pathspecFields(form), nil)
		if tc.expected == "" && len(got) == 0 {
			continue
		}
		if tc.expected == "" || len(got) != 1 || got[0].expected != tc.expected || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}
