package util

import (
	"strings"
	"testing"
)

func TestFormatHeader(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"\"\n" +
		`"Project-Id-Version: demo\nContent-T"` + "\n" +
		`"ype: text/plain; charset=UTF-8\nX: one\nX:  two \n"` + "\n"
	const bad = "msgid \"x\"\nmsgstr \"\"\n\"\xe9\"\n"
	for _, tc := range []struct{ data, reason string }{
		{header + header, "duplicate header"},
		{header + bad, "charset mismatch"},
		{strings.ToLower(header) + bad, "charset mismatch"},
		{strings.Replace(header, "Content-T", `X-Previous: charset=ISO-8859-1\nContent-T`, 1) + bad, ""},
		{strings.Replace(header, "UTF-8", "ASCII", 1) + bad, "charset mismatch"},
		{strings.Replace(header, "UTF-8", "ISO-8859-1", 1) + bad, ""},
		{strings.Replace(header, "UTF-8", "unknown", 1) + bad, ""},
		{header + strings.Replace(bad, "\xe9", `\351`, 1), ""},
		{header + strings.Replace(bad, "\xe9\"", "é\" # \xe9", 1), ""},
		{header, ""},
	} {
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "de.po"}, "de", []byte(tc.data))
		items := a.findings.Ordered()
		if tc.reason == "" {
			if len(items) != 0 || a.status != CheckPassed {
				t.Errorf("unexpected findings for %q: %+v", tc.data, a)
			}
		} else if a.status != CheckFailed || len(items) != 1 || items[0].Reason != tc.reason || len(items[0].TargetGroups) == 0 {
			t.Errorf("expected %s for %q: %+v", tc.reason, tc.data, a)
		}
	}
	entries, _ := decodePoCatalog("", "", []byte(header))
	if decodedProject(entries) != "demo" || strings.Join(entries[0].Header[2:], "|") != "X: one|X:  two |" {
		t.Fatal("lost header fields")
	}
}
