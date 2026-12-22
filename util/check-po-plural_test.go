package util

import (
	"strings"
	"testing"
)

func TestFormatPlurals(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n!=1);\\n\"\n\n"
	const entry = `msgctxt "a" msgid "x" msgid_plural "xs" `
	const first = `msgstr[0] "a" `
	const valid = entry + first + `msgstr[1] ""`
	huge := strings.Repeat("9", 1000)
	for _, tc := range []struct{ data, reason string }{
		{`msgid "a" msgstr "x"`, ""},
		{entry + `msgstr[0] "" msgstr[1] "x"`, ""},
		{"#, fuzzy\n" + valid, ""},
		{"#= fuzzy\n" + valid, "missing Plural-Forms"},
		{valid, "missing Plural-Forms"},
		{entry, "missing form"},
		{entry + `msgstr "x"`, "missing form"},
		{header + valid, ""},
		{header + entry + `msgstr[0] ""`, ""},
		{header + "#, fuzzy\n" + entry + first, ""},
		{header + "#, fuzzy\n" + entry, "missing form"},
		{header + entry + `msgstr[0] "" msgstr[2] "xs"`, "invalid form index"},
		{header + "#, fuzzy\n" + entry + first + `msgstr[2] "xs"`, "invalid form index"},
		{strings.Replace(header, "2", "0", 1), "invalid nplurals"},
		{strings.Replace(header, "2", "-1", 1), "invalid nplurals"},
		{strings.Replace(header, "nplurals=2;", "", 1), "invalid nplurals"},
		{strings.Replace(header, "2", huge, 1) + valid, "form count"},
		{header + entry + first, "form count"},
		{header + entry + first + `msgstr[0] "b"`, "invalid form index"},
		{header + entry + first + `msgstr[2] "b"`, "invalid form index"},
		{header + entry + `msgstr[1] "b" msgstr[0] "a"`, "invalid form index"},
		{header + entry + first + `msgstr[` + huge + `] "b"`, "invalid form index"},
	} {
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(tc.data))
		items := a.findings.Ordered()
		if tc.reason == "" {
			if len(items) != 0 || a.status != CheckPassed {
				t.Errorf("unexpected findings for %q: %+v", tc.data, a)
			}
		} else if a.status != CheckFailed || len(items) != 1 || items[0].Reason != tc.reason || len(items[0].TargetGroups) == 0 {
			t.Errorf("expected %s for %q: %+v", tc.reason, tc.data, a)
		}
	}
}
