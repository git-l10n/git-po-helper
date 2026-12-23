package util

import (
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestFormatPlurals(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=(n!=1);\\n\"\n\n"
	repeated := strings.Replace(header, "Plural-Forms:", "Plural-Forms: Plural-Forms:", 1)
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
		{repeated + valid, ""},
		{strings.Replace(repeated, "2", "0", 1), "invalid nplurals"},
		{repeated + entry + first, "form count"},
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
		a := s.assessWithSnapshot(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(tc.data), nil, false)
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

func TestPluralFormula(t *testing.T) {
	const width = "plural result depends on word size"
	const outside = "plural result outside declared range"
	const oneForm = "\n\n" + `msgid "x" msgid_plural "xs" msgstr[0] "x"`
	tree := "1"
	for i := 0; i < 7; i++ {
		tree = "(" + tree + "+" + tree + ")"
	}
	for _, tc := range []struct {
		formula, entry, warning, failure string
	}{
		{"n ? 1/n : 0", "", "", ""},
		{"18446744073709551615+1", "", "", ""},
		{"4294967295+1", "", width, ""},
		{"65536*65536==0", "", width, ""},
		{"1/4294967296", "", width, ""},
		{"0-1", "", "", outside},
		{"n==1000 ? 2 : 0", "", "", outside},
		{"n==0 ? 4294967296 : 1/(1000-n)", "", width, errPluralZero.Error()},
		{"n ? 0 : n%0", "", "", errPluralZero.Error()},
		{"4294967296 ? 2 : 1/0", "", "", "plural expression fails on both word sizes"},
		{"", "", "", errPluralSyntax.Error()},
		{"n+", "", "", errPluralSyntax.Error()},
		{"18446744073709551616", "", errPluralUnsupported.Error(), ""},
		{strings.Repeat("!", maxPluralBytes) + "n", oneForm, errPluralLimit.Error(), "form count"},
		{"n ? 2 : " + tree, "", errPluralLimit.Error(), outside},
	} {
		data := `msgid "" msgstr "Plural-Forms: nplurals=2; plural=` + tc.formula + `;\n"` + tc.entry
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "fr.po"}, "fr", []byte(data))
		want := map[string]log.Level{tc.warning: log.WarnLevel, tc.failure: log.ErrorLevel}
		delete(want, "")
		for _, item := range a.findings.Ordered() {
			if level, ok := want[item.Reason]; !ok || level != item.Level || len(item.TargetGroups) == 0 {
				t.Errorf("%.40s: unexpected finding %+v", tc.formula, item)
			}
			delete(want, item.Reason)
		}
		status := CheckPassed
		if tc.failure != "" {
			status = CheckFailed
		}
		if len(want) > 0 || a.status != status {
			t.Errorf("%.40s: missing %v, status %v, want %v", tc.formula, want, a.status, status)
		}
	}
}

func TestPluralDistribution(t *testing.T) {
	s := checkSession{invocation: new(CheckInvocation)}
	key := catalogRevision{"abc", "po/fr.po"}
	assess := func(count, formula string) poAssessment {
		data := `msgid "" msgstr "Plural-Forms: nplurals=` + count + `; plural=` + formula + `;\n"`
		return s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: key.path, Revision: key.revision}, "fr", []byte(data))
	}
	a := assess("4294967296", "n == 1000 ? 4294967295 : n < 4 ? 0 : n < 9 ? 1 : 2")
	d := a.plurals
	if !d.known || len(d.hits) != 4 || d.hits[0] != 4 || d.hits[1] != 5 || d.hits[2] != 991 || d.hits[4294967295] != 1 {
		t.Fatalf("unexpected sample counts: %+v", d)
	}
	for i, want := range []bool{false, true, true, false} {
		if strict, ok := d.strict(uint64(i), 4); !ok || strict != want {
			t.Errorf("form %d: strict=%t known=%t", i, strict, ok)
		}
	}
	single := assess("1", "0").plurals
	if strict, ok := single.strict(0, 1); !ok || !strict || single.hits[0] != 1001 {
		t.Fatal(single)
	}
	for _, formula := range []string{"n+", "n ? 0 : 4294967296", "n ? 1 : 1/0", "n ? 1 : 2", strings.Repeat("!", maxPluralBytes) + "n"} {
		if _, ok := assess("2", formula).plurals.strict(1, 2); ok {
			t.Errorf("%.40s: trusted incomplete samples", formula)
		}
	}
	s.pending = &pendingFormats{head: key.revision, files: make(map[catalogRevision]pendingFile)}
	s.reportFormats(key, "fr.po", a)
	cached := s.pending.files[key].plurals
	if cached.expr == nil || cached.expr != d.expr || cached.hits[1] != 5 {
		t.Fatal("lost distribution before template check")
	}
	s.finishFormats(key, "fr.po", FormatFindings{})
	if len(s.pending.files) != 0 {
		t.Fatal("retained finished file")
	}
}
