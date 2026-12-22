package util

import (
	"cmp"
	"fmt"
	"strings"

	log "github.com/sirupsen/logrus"
)

type poFormatRule func(string, *FormatCoverage, []decodedPoEntry, *FormatFindings)

// Select the project from a reliable header even when a later entry
// prevents the legacy parser from loading the complete catalog.
func decodedProject(entries []decodedPoEntry) string {
	for _, e := range entries {
		if e.Obsolete || e.HasContext || len(e.Fields) != 2 ||
			e.Fields[0].Kind != poLineMsgid || e.Fields[0].Value != "" || e.Fields[1].Kind != poLineMsgstr {
			continue
		}
		for line := range strings.SplitSeq(e.Fields[1].Value, "\n") {
			name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if ok && strings.EqualFold(name, "Project-Id-Version") {
				if words := strings.Fields(value); len(words) > 0 {
					return words[0]
				}
				return ""
			}
		}
	}
	return ""
}

func (s *checkSession) assessFormats(native msgfmtResult, file *FileRevision, locale string, data []byte) poAssessment {
	var configErr error
	var warning string
	a := native.assessPo(file.File, file.Revision, data, nil, func(entries []decodedPoEntry, out *FormatFindings) {
		cfg := s.project(decodedProject(entries), file.File)
		coverage, err := NewFormatCoverage(cmp.Or(cfg.MinGettextVersion, "0.14"))
		if err != nil {
			configErr = err
			return
		}
		if msg := coverage.TakeWarning(); msg != "" {
			s.invocation.OverrideWarning.Do(func() { warning = msg })
		}
		for _, rule := range s.invocation.formatRules {
			rule(locale, coverage, entries, out)
		}
	})
	a.warning, a.configErr = warning, configErr
	if configErr != nil {
		a.status = CheckError
	}
	return a
}

func (a poAssessment) report(prompt string) {
	msgs, status := a.native.messages()
	ReportSection("Syntax check with msgfmt", status == CheckPassed, log.InfoLevel, prompt, msgs...)
	const title = "PO format compatibility"
	if a.warning != "" {
		ReportDiagnostic(title, log.WarnLevel, prompt, a.warning)
	}
	for _, err := range []error{a.configErr, a.extractionErr} {
		if err != nil {
			reportDiagnostics(title, log.ErrorLevel, reportAlways, prompt, []diagnostic{{Message: err.Error()}})
		}
	}
	for _, f := range a.findings.Ordered() {
		msg := fmt.Sprintf("%s:%d: %s %s %s", f.Path, f.FirstLine, f.Rule, f.Family, f.Reason)
		if f.HasForm {
			msg += fmt.Sprintf(" msgstr[%d]", f.Form)
		}
		if f.Argument > 0 {
			msg += fmt.Sprintf(" argument %d", f.Argument)
		}
		if f.Variable != "" {
			msg += " " + f.Variable
		}
		d := diagnostic{Message: msg}
		if f.Expected != "" || f.Actual != "" {
			d.Details = append(d.Details, diagnosticDetail{"Expected", []string{f.Expected}}, diagnosticDetail{"Actual", []string{f.Actual}})
		}
		d.Details = append(d.Details, diagnosticDetail{"Sources", f.Sources}, diagnosticDetail{"Targets", f.TargetGroups}, diagnosticDetail{"msgfmt", f.NativeDetails})
		reportDiagnostics(title, f.Level, reportFiltered, prompt, []diagnostic{d})
	}
}
