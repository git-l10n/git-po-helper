package util

import (
	"fmt"
	"strings"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
)

func TestRevisionAdvice(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.FixedZone("east", 3600)) }
	for _, tc := range []struct{ date, want string }{
		{"2026-01-02 16:30+0530", ""},
		{"2026-01-02 11:00:01+0000", "more than 24 hours"},
		{"1999-01-01 00:00-0800", ""},
		{"YEAR-MO-DA HO:MI+ZONE", "template"},
		{"2025-02-29 10:00+0000", "expected"},
		{"2026-01-01 00:00", "expected"},
		{"2026-01-01 00:00+2400", "expected"},
		{"2026-01-01 00:00-0160", "expected"},
		{"2026-01-01 00:00+0000\x1b", "expected"},
	} {
		h := &headerEvidence{fields: []headerDeclaration{{"po-revision-date", tc.date, 4, 5}}}
		got := headerAdvice(h, now)
		if tc.want == "" && len(got) == 0 {
			continue
		}
		if tc.want == "" || len(got) != 1 || !strings.Contains(got[0].message, tc.want) ||
			strings.Contains(got[0].message, "\x1b") || got[0].level != log.WarnLevel ||
			got[0].first != 4 || got[0].last != 5 || got[0].status() != CheckPassed {
			t.Errorf("%q: %+v", tc.date, got)
		}
	}
}

func TestContactAdvice(t *testing.T) {
	for _, contact := range []string{"French", "Jane Doe", "https://example.org", "team@example.org",
		"Team on behalf of FULL NAME <EMAIL@ADDRESS>", "LANGUAGE <LL@li.org>\x1b", "Language <LL@li.org>"} {
		h := &headerEvidence{fields: []headerDeclaration{
			{"Language-Team", contact, 2, 2}, {"Last-Translator", contact, 3, 3},
		}}
		if issues := headerAdvice(h, nil); len(issues) != 0 {
			t.Errorf("%q: %+v", contact, issues)
		}
	}
}

func TestMergeHeaderAdvice(t *testing.T) {
	data := strings.NewReplacer("Gitk", "Git", "2026-01-01 00:00+0000", "YEAR-MO-DA HO:MI+ZONE",
		"Translator <t@example.com>", "FULL NAME <EMAIL@ADDRESS>", "French", "LANGUAGE <LL@li.org>").Replace(quotedMIME)
	a := poAssessment{native: msgfmtResult{input: "fr.po"}}
	names := []string{"PO-Revision-Date", "Last-Translator", "Language-Team"}
	for _, name := range names {
		line := fmt.Sprintf("fr.po:2: warning: header field '%s' still has the initial default value", name)
		a.native.lines = append(a.native.lines, msgfmtLine{text: line})
	}
	a.checkGitHeader("fr.po", "abcdef0", []byte(data), nil)
	if a.status != CheckPassed || len(a.native.lines) != 0 || len(a.findings.items) != len(names) {
		t.Fatalf("%v %+v %+v", a.status, a.native.lines, a.findings.items)
	}
	for i, f := range a.findings.items {
		if f.Rule != "header.placeholder" || f.Level != log.WarnLevel || f.SourceField != names[i] ||
			len(f.NativeDetails) != 1 || strings.Contains(fmt.Sprint(f), "@") {
			t.Errorf("%+v", f)
		}
	}
}
