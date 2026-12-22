package util

import (
	"strconv"
	"strings"
	"testing"
)

func pluralTree(e *pluralExpr) string {
	if e.kind == "number" {
		return strconv.FormatUint(e.value, 10)
	}
	s := e.kind
	for _, arg := range e.args {
		if arg != nil {
			s += " " + pluralTree(arg)
		}
	}
	return s
}

func TestParsePlural(t *testing.T) {
	for input, want := range map[string]string{
		"n?1?2:3:4?5:6":         "? n ? 1 2 3 ? 4 5 6",
		"!n*2+3<4==5&&6||7?8:9": "? || && == < + * ! n 2 3 4 5 6 7 8 9",
		"!!(n+1)%2/3-4-5":       "- - / % ! ! + n 1 2 3 4 5",
		"(n?1:2)!=3>=4":         "!= ? n 1 2 >= 3 4",
	} {
		root, err := parsePlural(input)
		if err != nil {
			t.Errorf("%s: %v", input, err)
		} else if got := pluralTree(root); got != want {
			t.Errorf("%s: got %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{"", "()", "(n", "n)", "n n", "n!", "!", "-1", "n+", "n?", "n?:2", "n?1", "n?1:", "n?1:2:3", "n?1?2:3"} {
		if _, err := parsePlural(input); err != errPluralSyntax {
			t.Errorf("%q: got %v, want syntax error", input, err)
		}
	}
}

func TestPluralParserLimits(t *testing.T) {
	tree := "n"
	for nodes := 1; nodes < maxPluralNodes; nodes = 2*nodes + 1 {
		tree = "(" + tree + "+" + tree + ")"
	}
	for input, want := range map[string]error{
		tree:       nil,
		"!" + tree: errPluralLimit,
		strings.Repeat("!", maxPluralDepth-1) + "n":                                     nil,
		strings.Repeat("!", maxPluralDepth) + "n":                                       errPluralLimit,
		strings.Repeat("(", maxPluralDepth) + "n" + strings.Repeat(")", maxPluralDepth): errPluralLimit,
		strings.Repeat("n+", maxPluralDepth) + "n":                                      errPluralLimit,
		strings.Repeat("n?1:", maxPluralDepth) + "n":                                    errPluralLimit,
		"18446744073709551616":                                                          errPluralUnsupported,
	} {
		if _, err := parsePlural(input); err != want {
			t.Errorf("%.20s: got %v, want %v", input, err, want)
		}
	}
}
