package util

import (
	"errors"
	"strings"

	log "github.com/sirupsen/logrus"
)

type poFormatRule func(string, *FormatCoverage, []decodedPoEntry, *FormatFindings)

// Select the project from a reliable header even when a later entry
// prevents the legacy parser from loading the complete catalog.
func decodedProject(entries []decodedPoEntry) string {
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
	a := native.assessCatalog(file.File, file.Revision, data, nil, s.policy, func(entries []decodedPoEntry, out *FormatFindings, headerKnown bool) {
		cfg := s.project(decodedProject(entries), file.File)
		coverage, err := NewFormatCoverage(cfg.MinGettextVersion)
		if err != nil {
			configErr = err
			return
		}
		out.coverage = coverage
		if msg := coverage.TakeWarning(); msg != "" {
			s.invocation.OverrideWarning.Do(func() { warning = msg })
		}
		if checkFeatures {
			// Normal PO checks already run checkPoFeatures during project validation.
			checkStandaloneFeatures(locale, coverage.target, entries, out)
		}
		checkFormatHeader(locale, coverage, entries, out)
		checkFormatNewlines(locale, coverage, entries, out)
		plurals = checkFormatPlurals(locale, coverage, entries, out, headerKnown)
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
	headerPrompt := prompt
	if len(a.entries) > 0 && a.entries[0].Path != "" {
		e := a.entries[0]
		headerPrompt = catalogPrompt(e.Path, e.Revision)
	}
	a.reportCatalog(prompt, headerPrompt, "Syntax check with msgfmt")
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
	if s.report != nil && a.native.status == CheckPassed && a.native.input != "" {
		s.report.syntax++
		if !log.IsLevelEnabled(log.DebugLevel) {
			var lines []msgfmtLine
			for _, line := range a.native.lines {
				if line.kind != msgfmtStatistics {
					lines = append(lines, line)
				}
			}
			a.native.lines = lines
		}
	}
	p := s.pending
	if p != nil && p.head == key.revision && (p.head == "" || catalogPath(key.path)) {
		file, exists := p.files[key]
		// A template may supply missing format flags even on a clean PO.
		if a.plurals.expr != nil {
			file.plurals = a.plurals
		}
		immediate := FormatFindings{coverage: a.findings.coverage}
		file.findings.coverage = a.findings.coverage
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
func (s *checkSession) finishFormats(key catalogRevision, prompt string, additions FormatFindings) CheckResult {
	var findings FormatFindings
	if p := s.pending; p != nil {
		if file, ok := p.files[key]; ok {
			prompt, findings = file.prompt, file.findings
			delete(p.files, key)
		}
	}
	result := CheckPassed
	if findings.coverage == nil {
		findings.coverage = additions.coverage
	}
	for _, f := range additions.items {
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
