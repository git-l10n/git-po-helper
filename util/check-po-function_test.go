//go:build typo_function
// +build typo_function

package util

import "testing"

func TestFunctionFields(t *testing.T) {
	for _, tc := range []struct {
		src, dst, expected, observed string
	}{
		{"parse_one_signature() returned unknown hash algo", "échec de parse_one_signature", "()", ""},
		{"failed in parse_one_signature()", "échec de parse_one_signature(", "()", "("},
		{"failed in parse_one_signature()", "échec de parse_one_signature(arg)", "", ""},
		{"parse_one_signature() failed", "échec de parse_une_signature()", "parse_one_signature", "parse_une_signature"},
		{"failed utime() on %s", "échec de utimes() sur %s", "utime", "utimes"},
		{"failed utime() on %s", "échec sur %1$s avec utime()", "", ""},
		{"failed utime() on %s", "theip ar utime () ar %s", "", ""},
		{"failed utime() on %s", "theip ar utime (arg) ar %s", "", ""},
		{"uname() and utime()", "utime() puis uname()", "", ""},
		{"uname() and utime()", "utime() puis uname", "()", ""},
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
