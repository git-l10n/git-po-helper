package util

import (
	"errors"
	"fmt"
	"strings"

	log "github.com/sirupsen/logrus"
)

type poFormatRule func(string, *FormatCoverage, []decodedPoEntry, *FormatFindings)

// Select the project from a reliable header even when a later entry
// prevents the legacy parser from loading the complete catalog.
func decodedProject(entries []decodedPoEntry) string {
	for i := range entries {
		e := &entries[i]
		if e.Obsolete || e.HasContext || len(e.Fields) != 2 ||
			e.Fields[0].Kind != poLineMsgid || e.Fields[0].Value != "" || e.Fields[1].Kind != poLineMsgstr {
			continue
		}
		e.Header = strings.Split(e.Fields[1].Value, "\n")
	}
	for _, e := range entries {
		for _, line := range e.Header {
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
	return s.assessWithSnapshot(native, file, locale, data, nil, true)
}

func (s *checkSession) assessWithSnapshot(native msgfmtResult, file *FileRevision, locale string, data []byte, snap *templateSnapshot, checkFeatures bool) poAssessment {
	var plurals pluralDistribution
	var configErr error
	var warning string
	a := native.assessPo(file.File, file.Revision, data, nil, func(entries []decodedPoEntry, out *FormatFindings) {
		cfg := s.project(decodedProject(entries), file.File)
		coverage, err := NewFormatCoverage(cfg.MinGettextVersion)
		if err != nil {
			configErr = err
			return
		}
		if msg := coverage.TakeWarning(); msg != "" {
			s.invocation.OverrideWarning.Do(func() { warning = msg })
		}
		if checkFeatures {
			// Normal PO checks already run checkPoFeatures during project validation.
			checkStandaloneFeatures(locale, coverage.target, entries, out)
		}
		checkFormatHeader(locale, coverage, entries, out)
		checkFormatNewlines(locale, coverage, entries, out)
		plurals = checkFormatPlurals(locale, coverage, entries, out)
		formatParsers().check(locale, coverage, entries, plurals, out)
		for _, e := range entries {
			compareTrustedFlags(locale, nil, e, out)
		}
		snap.checkTrusted(locale, coverage, entries, plurals, out)
		for _, rule := range s.invocation.formatRules {
			rule(locale, coverage, entries, out)
		}
	})
	a.plurals = plurals
	a.warning, a.configErr = warning, configErr
	if configErr != nil {
		a.status = CheckError
	}
	return a
}

// Core copies, nested paths, inherited blobs and merged catalogs only
// undergo format checks. Use the reliable entries from that same pass.
func checkStandaloneFeatures(locale string, target GettextTargetVersion, entries []decodedPoEntry, out *FormatFindings) {
	before015 := target.Compare(measuredVersion("0.15")) < 0
	if target.Compare(measuredVersion("0.16")) >= 0 {
		return
	}
	for _, e := range entries {
		var previous GettextEntry
		for _, line := range e.Lines {
			if line.Kind == poLineCommentPrev || line.Kind == poLineObsoletePrev {
				previous.Comments = append(previous.Comments, line.Raw)
			}
		}
		var reason string
		switch {
		case before015 && e.HasContext:
			reason = "msgctxt not supported by gettext below 0.15"
		case before015 && !e.Obsolete && previous.HasPreviousMsgctxt():
			reason = "previous msgctxt (#|) not supported by gettext below 0.15"
		case e.Obsolete && (previous.HasPreviousMsgctxt() || previous.HasPreviousMsgidPlural()):
			reason = "obsolete previous (#~|) not supported by gettext below 0.16"
		default:
			continue
		}
		key := declarationKey(locale, e)
		key.Rule, key.Reason = "format.compatibility", reason
		out.Add(FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel, Sources: []string{"Go"}})
	}
}

func (a poAssessment) report(prompt string) {
	msgs, status := a.native.messages()
	ReportSection("Syntax check with msgfmt", status == CheckPassed, log.InfoLevel, prompt, msgs...)
	a.reportCompatibility(prompt)
}

func (a poAssessment) reportCompatibility(prompt string) {
	const title = "PO format compatibility"
	if a.warning != "" {
		ReportDiagnostic(title, log.WarnLevel, prompt, a.warning)
	}
	for _, err := range []error{a.configErr, a.extractionErr} {
		if err != nil {
			reportDiagnostics(title, log.ErrorLevel, reportAlways, prompt, []diagnostic{{Message: err.Error()}})
		}
	}
	a.findings.report(prompt)
}

func (s *FormatFindings) report(prompt string) {
	const title = "PO format compatibility"
	for _, f := range s.Ordered() {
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

// Only the selected Git revision can receive additional template evidence.
// Keep display records separate from the already counted catalog status.
type pendingFormats struct {
	head  string
	order []catalogRevision
	files map[catalogRevision]pendingFile
}

type pendingFile struct {
	plurals  pluralDistribution
	prompt   string
	findings FormatFindings

	extractionFailure string
}

func (s *checkSession) beginFormats(head string) {
	if s.git != nil && s.formatsEnabled() && s.git.GetEffectiveAction() != DefaultPotActionNo {
		s.pending = &pendingFormats{head: head, files: make(map[catalogRevision]pendingFile)}
	}
}

func (s *checkSession) reportFormats(key catalogRevision, prompt string, a poAssessment) {
	p := s.pending
	if p != nil && p.head == key.revision && (p.head == "" || catalogPath(key.path)) {
		file, exists := p.files[key]
		// A template may supply missing format flags even on a clean PO.
		if a.plurals.expr != nil {
			file.plurals = a.plurals
		}
		var immediate FormatFindings
		for _, f := range a.findings.items {
			if f.Phase != "translation" || f.Rule != "format.argument-mismatch" {
				immediate.Add(f)
				continue
			}
			file.findings.Add(f)
		}
		if cause := errors.Unwrap(a.extractionErr); cause != nil {
			file.extractionFailure = cause.Error()
		}
		if file.extractionFailure != "" || file.plurals.expr != nil || len(file.findings.items) > 0 {
			if !exists {
				p.order = append(p.order, key)
				file.prompt = prompt
			}
			p.files[key] = file
		}
		a.findings = immediate
	}
	a.report(prompt)
}

// Count only template additions here. The history result is already final.
func (s *checkSession) finishFormats(key catalogRevision, prompt string, additions []FormatFinding) CheckResult {
	var findings FormatFindings
	if p := s.pending; p != nil {
		if file, ok := p.files[key]; ok {
			prompt, findings = file.prompt, file.findings
			delete(p.files, key)
		}
	}
	result := CheckPassed
	for _, f := range additions {
		findings.Add(f)
		if f.Level <= log.ErrorLevel {
			result = CheckFailed
		}
	}
	findings.report(prompt)
	return result
}

func (s *checkSession) drainFormats() {
	if p := s.pending; p != nil {
		for _, key := range p.order {
			if file, ok := p.files[key]; ok {
				file.findings.report(file.prompt)
			}
		}
		s.pending = nil
	}
}
