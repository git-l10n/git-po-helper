package util

import (
	"strings"
	"testing"
)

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
		{"Run git cat-file -e", "執行 git cat-file -z", "-e", "-z"},
		{"Run git cat-file -e", "執行 git cat-file -e", "", ""},
		{"see /git cat-file -e", "見 /git cat-file -z", "", ""},
		{"try git cat-file -e then -f", "試試 git cat-file -e 然後 -n", "", ""},
		{"a hyphen -e in prose", "un tiret -z en prose", "", ""},
		{"use 'git cat-file -e' in prose -p", "use 'git cat-file -e' in prose -t", "", ""},
		{"git commit -m \"-e\"", "git commit -m \"-z\"", "", ""},
		{"git show | grep -e", "git show | grep -z", "", ""},
		{"git hook run [--to-stdin=<path>] [(-j|--jobs) <n>]\n<hook-name> [-- <hook-args>]", "git hook run\n  [--to-stdin=<yol>] [(-j|--jobs) <n>] <kanca-adı> [-- <arg>]", "", ""},
		{"git hook run [(-j|--jobs) <n>]", "git hook run\n  [(-x|--jobs) <n>]", "-j", "-x"},
		{"git hook run\n<hook-name> [-- <hook-args>]", "git hook run\nКУКА [-- АРГУМЕНТИ…]", "", ""},
		{"git hook run\n<hook-name> [-- <hook-args>]", "git hook run\n<nama kait> [-- <argumen kait>]", "", ""},
		{"git hook run\n<hook-name> [-- <hook-args>]", "git hook run\n<nama kait> [<argumen kait>]", "--", ""},
		{"git hook run\n<nama kait> prose [-x]", "git hook run\n<nama kait> prose [-y]", "", ""},
		{"git bisect start\n[<bad> [<good>...]] [--]", "git bisect start\n[ЛОШО [ДОБРО…]] [--]", "", ""},
		{"git last-modified\n[<rev>] [[--] <path>]", "git last-modified\n[ВЕРСИЯ] [[--] ПЪТ…]", "", ""},
		{"git hook run [-j]\n   git clean [-n]", "git hook run [-j]\n   git clean [-f]", "[-n]", "[-f]"},
		{"git cat-file -e\n(see 'git help cat-file')", "git cat-file -x\n(voir 'git help cat-file')", "-e", "-x"},
		{"git cat-file -e\n(see flag -p)", "git cat-file -e\n(voir option -t)", "", ""},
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

func TestShortOptionKeepsSwedishFormatWarning(t *testing.T) {
	form := typoForm{locale: "sv", source: "git verify-tag [-v | --verbose] [--format=<format>] <tag>...", target: "git verify-tag [-v | --verbose] [--format=<format] <tagg>..."}
	got := evaluateTypoForm(form, false, shortOptionFields)
	if len(got) != 1 || got[0].rule != "keep-word" || got[0].word() != "--format=<...>..." || got[0].reviewOverlap {
		t.Fatalf("expected independent legacy format warning, got %+v", got)
	}
}

func TestDefaultShortOptionCheck(t *testing.T) {
	const source = "Run git cat-file -e"
	if msgs, ok := checkTyposInPoEntry("zh_TW", source, "執行 git cat-file -e"); !ok {
		t.Fatalf("valid translation: %v", msgs)
	}
	msgs, ok := checkTyposInPoEntry("zh_TW", source, "執行 git cat-file -z")
	if ok || !strings.Contains(strings.Join(msgs, "\n"), `git short option or separator: expected "-e", found "-z"`) {
		t.Fatalf("missed flag substitution: %v", msgs)
	}
}
