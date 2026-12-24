package util

import (
	"errors"
	"fmt"
	"time"

	log "github.com/sirupsen/logrus"
)

// Only a catalog rejection or an ambiguous mapping can be explained by
// the rejected input. A failed tool or corrupt tool output is independent.
var errPoContent = errors.New("cannot recover PO content")

func (r msgfmtResult) extractionStatus(err error) CheckResult {
	if err != nil && !(r.status == CheckFailed && errors.Is(err, errPoContent)) {
		return CheckError
	}
	return r.status
}

type poAssessment struct {
	core          *coreLocations
	entries       []decodedPoEntry
	plurals       pluralDistribution
	native        msgfmtResult
	findings      FormatFindings
	extractionErr error
	configErr     error
	warning       string
	status        CheckResult
}

func (r msgfmtResult) assessCatalog(path, revision string, data []byte, readErr error, policy projectPolicy,
	rules func([]decodedPoEntry, *FormatFindings, bool)) poAssessment {
	assessment := poAssessment{native: r, status: r.status}
	if readErr != nil {
		assessment.extractionErr = readErr
		assessment.status = CheckError
		return assessment
	}
	extracted, err := extractPoForChecks(path, revision, data)
	assessment.entries = extracted.Original
	// A recovered header may decode successfully without matching the
	// original. Check before filtering so failed decodes also count.
	headerKnown := policy == genericProject || verifyHeaderEvidence(assessment.entries) == nil
	var reliable []decodedPoEntry
	for _, entry := range extracted.Original {
		if entry.DecodeErr == nil {
			if headerKnown || entry.Evidence == nil {
				reliable = append(reliable, entry)
			}
		} else if assessment.extractionErr == nil && r.extractionStatus(err) == CheckError {
			assessment.extractionErr = fmt.Errorf("%s: %v: %w", path, entry.DecodeErr, err)
			assessment.status = CheckError
		}
	}
	rules(reliable, &assessment.findings, headerKnown)
	for _, finding := range assessment.findings.items {
		if finding.Level <= log.ErrorLevel {
			assessment.status = assessment.status.Merge(CheckFailed)
		}
	}
	assessment.associateNative(extracted.Original)
	return assessment
}

func (a *poAssessment) checkMetadata(po *GettextPO, project string) {
	add := func(rule, field, message string, line, occurrence int) {
		a.findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{
			Rule: rule, SourceField: field, Reason: message, FirstLine: line, LastLine: line, Occurrence: occurrence,
		}, Level: log.ErrorLevel, Sources: []string{"Go"}})
		a.status = a.status.Merge(CheckFailed)
	}
	for i, d := range checkPoMetaEscapeChars(po, a.entries) {
		add("header.escape", "", d.Message, d.Line, i+1)
	}
	if project == "" {
		line := 0
		if headers := projectHeaders(a.entries); len(headers) == 1 {
			line = headers[0].msgstr
		}
		add("header.project", "Project-Id-Version", "project name is not defined in PO file", line, 0)
	}
}

func (a *poAssessment) checkGitHeader(path, revision string, data []byte, now func() time.Time) {
	var err error
	if a.entries == nil {
		var extracted poExtraction
		extracted, err = extractPoEvidence(path, revision, data, false)
		a.entries = extracted.Original
	} else if a.extractionErr == nil {
		err = verifyHeaderEvidence(a.entries)
	}
	if err != nil && a.native.extractionStatus(err) == CheckError {
		a.extractionErr, a.status = err, CheckError
	}
	h, issues := checkGitDeclarations(a.entries, false)
	locale, language := checkGitLocale(path, h)
	issues = append(issues, language...)
	issues = append(issues, checkGitMIME(h)...)
	issues = append(issues, headerAdvice(h, now)...)
	issues = append(issues, pluralAdvice(h, locale, a.plurals, singleFormLocales)...)
	issues = append(issues, checkGitUTF8(data, a.entries)...)
	a.mergeGit(path, revision, data, a.entries, issues)
}
