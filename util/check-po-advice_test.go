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

func TestPluralAdvice(t *testing.T) {
	const one = `msgid "item" msgid_plural "items" msgstr[0] "a"`
	const two = one + ` msgstr[1] "b"`
	const normal = "nplurals=2; plural=(n != 1);"
	for _, tc := range []struct {
		file, language, declaration, body string
		want                              int
		status                            CheckResult
	}{
		{"zh_TW", "zh-TW", normal, two, 1, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=n==1;", two, 1, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=n==1000;", two, 1, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=1; plural=0;", one, 0, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=1; plural=n-n;", one, 0, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=1;", two, 0, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=n>1000;", two, 0, CheckPassed},
		{"zh_CN", "zh_CN", normal, two, 0, CheckPassed},
		{"zh_CN", "zh_CN", "nplurals=2; plural=n==1?0:1;", two, 0, CheckPassed},
		{"fr", "fr", normal, two, 0, CheckPassed},
		{"bg", "bg", "Plural-Forms: " + normal, two, 0, CheckPassed},
		{"zh_TW", "zh_CN", normal, two, 0, CheckFailed},
		{"zh_CN", "zh_TW", normal, two, 0, CheckFailed},
		{"zh_TW", "zh_TW@custom", normal, two, 0, CheckPassed},
		{"zh_TW", "zh_TW", "", "", 0, CheckPassed},
		{"zh_TW", "zh_TW", normal, "", 0, CheckPassed},
		{"zh_TW", "zh_TW", normal, "#, fuzzy\n" + two, 0, CheckPassed},
		{"zh_TW", "zh_TW", normal, strings.Replace(two, `"a"`, `""`, 1), 0, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=n==1000?4294967296:n%2;", two, 0, CheckPassed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=n+;", two, 0, CheckFailed},
		{"zh_TW", "zh_TW", "nplurals=2; plural=n%3;", two, 0, CheckFailed},
	} {
		header, _, _ := strings.Cut(quotedMIME, "\n\n")
		header = strings.NewReplacer("Gitk", "Git", "Language: fr", "Language: "+tc.language).Replace(header)
		if tc.declaration != "" {
			header += "\n" + `"Plural-Forms: ` + tc.declaration + `\n"`
		}
		data := []byte(header + "\n\n" + tc.body + "\n")
		path := tc.file + ".po"
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessWithSnapshot(msgfmtResult{status: CheckPassed}, &FileRevision{File: path}, tc.file, data, nil, false)
		a.checkGitHeader(path, "", data, nil)
		got := 0
		for _, f := range a.findings.items {
			if f.Rule == "header.plural-forms" {
				got++
				if f.Level != log.WarnLevel || f.SourceField != "Plural-Forms" || f.FirstLine != 11 {
					t.Errorf("unexpected advice: %+v", f)
				}
			}
		}
		if got != tc.want || a.status != tc.status {
			t.Errorf("%+v: status %v, findings %+v", tc, a.status, a.findings.items)
		}
		if strings.Contains(tc.declaration, "n%3") && (len(a.findings.items) != 1 || a.findings.items[0].Reason != "plural result outside declared range") {
			t.Errorf("expected one range error: %+v", a.findings.items)
		}
		if tc.want == 1 {
			h, _ := checkGitDeclarations(a.entries, false)
			locale, _ := checkGitLocale(path, h)
			if len(pluralAdvice(h, locale, a.plurals, nil)) != 0 {
				t.Error("unexpected advice with empty allowlist")
			}
			var disabled poAssessment
			disabled.checkGitHeader(path, "", data, nil)
			if len(disabled.findings.items) != 0 {
				t.Errorf("analysis disabled: %+v", disabled.findings.items)
			}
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
