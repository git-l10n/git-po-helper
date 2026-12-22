package util

import (
	"slices"
	"testing"
)

func TestFormatNewlines(t *testing.T) {
	const bad = `msgid "a\012" msgstr "b\\n"`
	const plural = `msgid "a\n" msgid_plural "as\n" `
	for _, tc := range []struct {
		data, reason string
		form         int
	}{
		{bad, "end", -1},
		{`msgid "a" msgstr "\nb"`, "begin", -1},
		{`msgid "\012a" msgstr "b"`, "begin", -1},
		{`msgid "a" msgstr "b\n"`, "end", -1},
		{`msgid "\na\012" msgstr "\012b" "\n"`, "", -1},
		{`msgid "a\n" msgstr ""`, "", -1},
		{"#, fuzzy\n" + bad, "", -1},
		{"#~ msgid \"a\"\n#~ msgstr \"b\\n\"", "", -1},
		{plural + `msgstr[0] "" msgstr[1] "b"`, "", -1},
		{plural + `msgstr[0] "b\n" msgstr[1] ""`, "end", 1},
		{plural + `msgstr[0] "b" msgstr[1] "bs\n"`, "end", 0},
		{plural + `msgstr[0] "b\n" msgstr[3] "bs"`, "end", 3},
		{plural + `msgstr[1] "b"`, "", -1},
		{`msgid "a" msgid_plural "as" msgstr[0] "b" msgstr[1] ""`, "", -1},
	} {
		c, _ := NewFormatCoverage("0.14")
		a := (msgfmtResult{status: CheckPassed}).assessPo("fr.po", "", []byte(tc.data), nil, func(entries []decodedPoEntry, out *FormatFindings) {
			checkFormatNewlines("fr", c, entries, out)
		})
		items := a.findings.Ordered()
		if tc.reason == "" {
			if a.status != CheckPassed || len(items) != 0 {
				t.Errorf("unexpected findings for %q: %+v", tc.data, a)
			}
		} else if a.status != CheckFailed || len(items) != 1 || items[0].Rule != "format.newline" ||
			items[0].Reason != tc.reason || items[0].HasForm != (tc.form >= 0) || items[0].Form != max(0, tc.form) {
			t.Errorf("wrong findings for %q: %+v", tc.data, a)
		}
	}
}

func TestMixedFuzzyNewline(t *testing.T) {
	const data = "#, c-format\n#= fuzzy\n" + `msgid "a" msgid_plural "as\n" msgstr[0] "b" msgstr[1] "bs"`
	const diagnostic = "fr.po:3: 'msgid' and 'msgid_plural' entries do not both end with '\\n'"
	r := msgfmtResult{input: "fr.po", status: CheckFailed, lines: []msgfmtLine{{msgfmtDiagnostic, diagnostic}}}
	for _, minimum := range []string{"0.23", "0.26"} {
		c, _ := NewFormatCoverage(minimum)
		a := r.assessPo("fr.po", "rev", []byte(data), nil, func(entries []decodedPoEntry, out *FormatFindings) {
			checkFormatNewlines("fr", c, entries, out)
		})
		items := a.findings.Ordered()
		if minimum == "0.26" {
			if len(items) != 0 || len(a.native.lines) != 1 {
				t.Fatalf("unexpected fuzzy match: %+v", a)
			}
		} else if len(items) != 1 || !slices.Equal(items[0].TargetGroups, []string{"0.23"}) ||
			!slices.Equal(items[0].NativeDetails, []string{diagnostic}) || len(a.native.lines) != 0 {
			t.Fatalf("missing plural source match: %+v", a)
		}
	}
}
