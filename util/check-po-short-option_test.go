package util

import "testing"

func TestShortOptions(t *testing.T) {
	for _, tc := range []struct{ src, dst, want, got string }{
		{"git cat-file (-e | -p | -t | -s) <object>", "git cat-file (-z | -p | -t | -s) <objet>", "-e", "-z"},
		{"try 'git cat-file -e'", "试试「git cat-file」", "-e", ""},
		{"git add [<options>] [--] <pathspec>...", "git add [选项] <路径>...", "[--]", ""},
		{"git add [--] <path>", "git add -- <chemin>", "[--]", "--"},
		{"git add -- -e", "git add -- -z", "", ""},
		{"git clean [-f] [-n]", "git clean [-n] [-f]", "", ""},
		{"git hash-object [-t <type>] [-w] --stdin-paths [--no-filters]", "git hash-object -t <类型> [-w] --stdin-paths [--no-filters]", "[", ""},
		{"git hash-object [-t <type>] [-w]", "git hash-object [-w] [-t <类型>]", "", ""},
		{"git hash-object -t <type>", "git hash-object [-t <类型>]", "-t", "["},
		{"git clean -f -n", "git clean -fn", "", ""},
		{"git clean [-n]", "git clean [-n", "", ""},
		{"git clean -n\ngit clean -f", "git clean -f\ngit clean -z", "-n", "-z"},
		{"git clean -n\ngit clean -f", "git clean -x\ngit clean -z", "", ""},
		{"git clean -n\ngit clean -n", "git clean -n\ngit clean -z", "-n", "-z"},
		{"a hyphen -e in prose", "un tiret -z en prose", "", ""},
		{"use 'git cat-file -e' in prose -p", "use 'git cat-file -e' in prose -t", "", ""},
		{"git commit -m \"-e\"", "git commit -m \"-z\"", "", ""},
		{"git show | grep -e", "git show | grep -z", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, shortOptionFields(form), nil)
		if tc.want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.want || got[0].observed != tc.got {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}
