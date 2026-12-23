package util

import (
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestCompactFormatReport(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	coverage, err := NewFormatCoverage("0.14")
	if err != nil {
		t.Fatal(err)
	}
	a := poAssessment{}
	a.findings.coverage = coverage
	old := coverage.groups[0].Versions
	// A second source can add earlier versions to an existing finding.
	all := appendDistinct(appendDistinct(nil, coverage.groups[1].Versions), old)
	a.findings.Add(FormatFinding{
		FormatFindingKey: FormatFindingKey{FirstLine: 190, Rule: "format.argument-mismatch", Family: "c", Reason: "type", Argument: 1, Expected: "%s", Actual: "%d"},
		Level:            log.ErrorLevel, Sources: []string{"Go"}, TargetGroups: old,
	})
	a.findings.Add(FormatFinding{
		FormatFindingKey: FormatFindingKey{FirstLine: 218, Rule: "format.flags", Reason: "conflict", Actual: "c-format, no-c-format"},
		Level:            log.ErrorLevel, Sources: []string{"Go"},
	})
	a.findings.Add(FormatFinding{
		FormatFindingKey: FormatFindingKey{FirstLine: 229, Rule: "format.argument-mismatch", Family: "c", Reason: "missing", HasForm: true, Form: 1, Argument: 1, Expected: "%d"},
		Level:            log.ErrorLevel, Sources: []string{"Go"}, TargetGroups: all,
	})
	a.findings.Add(FormatFinding{
		FormatFindingKey: FormatFindingKey{FirstLine: 236, Rule: "format.newline", Reason: "end", Actual: "msgstr without newline"},
		Level:            log.ErrorLevel, Sources: []string{"Go", "native"}, NativeDetails: []string{"original diagnostic"}, TargetGroups: all,
	})
	a.findings.Add(FormatFinding{
		FormatFindingKey: FormatFindingKey{FirstLine: 250, Rule: "format.argument-mismatch", Family: "perl", Reason: "unsupported directive in msgstr", Actual: "%Q\nmore"},
		Level:            log.WarnLevel, Sources: []string{"Go"},
	})
	render := func(level log.Level) string {
		log.SetLevel(level)
		return adviceOutput(t, func() { a.reportCompatibility("[zh_CN.po]") })
	}
	out := render(log.InfoLevel)
	want := []string{
		"PO format compatibility",
		"[zh_CN.po:190]  c-format: argument 1 expects %s, got %d [Go, gettext <= 0.23]",
		"[zh_CN.po:218]  conflicting flags: c-format, no-c-format [Go]",
		"[zh_CN.po:229]  c-format: msgstr[1] missing argument 1 (%d) [Go]",
		"[zh_CN.po:236]  msgstr does not end with '\\n' [Go, msgfmt]",
		"WARNING [zh_CN.po:250]  perl-format: unsupported directive in msgstr: %Q\\nmore [Go]",
	}
	if strings.Count(out, "\n") != len(want) {
		t.Fatal(out)
	}
	for _, s := range want {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in %s", s, out)
		}
	}
	if out := render(log.ErrorLevel); strings.Contains(out, "WARNING") || strings.Count(out, "ERROR") != 4 {
		t.Error(out)
	}
	if out := render(log.DebugLevel); !strings.Contains(out, "Targets: 0.14.4, 0.15–0.19, 0.21–0.23, 0.26, 1.0") || strings.Count(out, "original diagnostic") != 1 {
		t.Error(out)
	}
}

func TestFormatTargetLabels(t *testing.T) {
	for minimum, want := range map[string]string{"0.14": "gettext >= 0.26", "0.26": ""} {
		c, err := NewFormatCoverage(minimum)
		if err != nil {
			t.Fatal(err)
		}
		s := FormatFindings{coverage: c}
		if got := s.targetLabel([]string{"0.26", "1.0"}); got != want {
			t.Errorf("minimum %s: %q", minimum, got)
		}
	}
}
