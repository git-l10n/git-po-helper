package util

import (
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestArgumentDispatch(t *testing.T) {
	parse := func(value string) (formatArguments, *argumentIssue) {
		if strings.Contains(value, "%?") {
			return nil, &argumentIssue{unsupported: "%?"}
		}
		args := formatArguments{}
		if i := strings.IndexByte(value, '%'); i >= 0 {
			args[argumentID{position: 1}] = value[i : i+2]
		}
		return args, nil
	}
	p := argumentParsers{"c": parse, "perl": parse, "sh": parse}
	check := func(minimum, data string) poAssessment {
		c, _ := NewFormatCoverage(minimum)
		return (msgfmtResult{status: CheckPassed}).assessPo("fr.po", "rev", []byte(data), nil, func(entries []decodedPoEntry, out *FormatFindings) {
			d := checkPluralFormula("(n == 1)", "2", FormatFindingKey{}, nil, out)
			p.check("fr", c, entries, d, out)
		})
	}
	const bad = `msgid "Hello %s" msgstr "Hello %d"`
	for _, flags := range []string{"", "#, fuzzy, c-format", "#= fuzzy, c-format", "#, c-format\n#= fuzzy", "#= c-format\n#, fuzzy", "#, no-c-format"} {
		if a := check("1.1", flags+"\n"+bad); a.status != CheckPassed || len(a.findings.items) != 0 {
			t.Errorf("%q: %+v", flags, a)
		}
	}
	for _, prefix := range []string{"#, ", "#= ", "#= possible-"} {
		a := check("1.1", prefix+"c-format\n"+bad)
		if a.status != CheckFailed || len(a.findings.items) != 1 {
			t.Fatal(a)
		}
		f := a.findings.items[0]
		if f.Family != "c" || f.Argument != 1 || f.Reason != "type" || f.SourceField != "msgid" || len(f.TargetGroups) != 0 {
			t.Error(f)
		}
	}
	for _, data := range []string{`msgid "%?" msgstr "%d"`, `msgid "%s" msgstr "%?"`} {
		a := check("1.1", "#= c-format\n"+data)
		if a.status != CheckPassed || len(a.findings.items) != 1 || a.findings.items[0].Level != log.WarnLevel {
			t.Error(a)
		}
	}
	const plural = `msgid "One" msgid_plural "%d files" msgstr[0] `
	for _, tc := range []struct {
		flags, forms, reason string
		form                 int
	}{
		{"", `"%d" msgstr[1] "One"`, "", 0},
		{"", `"Many" msgstr[1] "One"`, "missing", 0},
		{", range: 0..1", `"Many" msgstr[1] "One"`, "", 0},
		{"", `"%d" msgstr[1] "%s"`, "type", 1},
	} {
		a := check("0.14", "#, c-format, perl-format, sh-format"+tc.flags+"\n#= fuzzy\n"+plural+tc.forms)
		if tc.reason == "" && len(a.findings.items) != 0 || tc.reason != "" && (a.status != CheckFailed || len(a.findings.items) != 3) {
			t.Fatal(a)
		}
		for _, f := range a.findings.items {
			if f.Reason != tc.reason || f.Form != tc.form || !f.HasForm || f.SourceField != "msgid_plural" {
				t.Error(f)
			}
		}
	}
}
