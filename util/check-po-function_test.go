package util

import (
	"strings"
	"testing"
)

func TestDefaultFunctionCheck(t *testing.T) {
	po := &GettextPO{Entries: []GettextEntry{{
		MsgID:  "parse_one_signature() returned unknown hash algo",
		MsgStr: []string{"échec de parse_one_signature ()"},
	}}}
	if msgs, ok := checkTyposInPo("fr", po); !ok {
		t.Fatalf("valid function call: %v", msgs)
	}
	po.Entries[0].MsgStr[0] = "échec de parse_one_signature"
	msgs, ok := checkTyposInPo("fr", po)
	if ok || !strings.Contains(strings.Join(msgs, "\n"), `function-parens: expected "()", found ""`) {
		t.Fatalf("missed missing parentheses: %v", msgs)
	}
}

func TestFunctionFields(t *testing.T) {
	for _, tc := range []struct {
		src, dst, expected, observed string
	}{
		{"parse_one_signature() returned unknown hash algo", "échec de parse_one_signature", "()", ""},
		{"failed in parse_one_signature()", "échec de parse_one_signature(", "()", "("},
		{"failed in parse_one_signature()", "échec de parse_one_signature (", "()", "("},
		{"failed in parse_one_signature()", "échec de parse_one_signature(arg)", "", ""},
		{"parse_one_signature() failed", "échec de parse_une_signature()", "parse_one_signature", "parse_une_signature"},
		{"failed utime() on %s", "échec de utimes() sur %s", "utime", "utimes"},
		{"failed utime() on %s", "échec sur %1$s avec utime()", "", ""},
		{"failed utime() on %s", "theip ar utime () ar %s", "", ""},
		{"failed utime() on %s", "theip ar utime (arg) ar %s", "", ""},
		{"uname() and utime()", "utime() puis uname()", "", ""},
		{"`uname()` and `utime()`", "utime() puis uname", "()", ""},
		{"uname() and utime()", "other() puis another()", "", ""},
		{"parse_one_signature() failed", "parse_one_signature_extra", "", ""},
		{"use the function (if available)", "utiliser la fonction", "", ""},
		{"use parse_one_signature in the text", "utiliser un identifiant", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, functionFields(form), nil)
		if tc.expected == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.expected || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}

func TestFunctionProseFallback(t *testing.T) {
	for _, tc := range []struct{ src, dst string }{
		{"confusion beyond insanity in parse_pack_objects()", "фатална грешка във функцията „parse_pack_objects“"},
		{"failed utime() on %s", "неуспешно задаване чрез „utime“ на „%s“"},
		{"failed utime() on '%s'", "неуспешно задаване чрез „utime“ на „%s“"},
		{"parse_one_signature() is the function to inspect", "voir la fonction parse_one_signature"},
		{"consult parse_one_signature() for details", "voir parse_one_signature"},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		if fields := functionFields(form); len(fields) != 0 {
			t.Errorf("%q: claimed prose fields %+v", tc.src, fields)
		}
	}
}
