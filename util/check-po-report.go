package util

import (
	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

// poReport belongs to one direct check-po call, even when a fixed
// template replaces its initial session. Nested checks share the file.
type poReport struct {
	files   []poFileResult
	current *poFileResult
}

type poFileResult struct {
	path         string
	pot          bool
	result       CheckResult
	syntaxPassed int
	issues       map[poIssue]int
}

// Aggregate only primary findings, after policy and evidence merging but
// before visibility filtering. No excerpts need to outlive the catalog.
type poIssue struct {
	category, rule string
	level          log.Level
}

func currentPOFile() *poFileResult {
	if inv := reportingCheck.Load(); inv != nil && inv.poReport != nil {
		return inv.poReport.current
	}
	return nil
}

func (f *poFileResult) count(category, rule string, level log.Level, n int) {
	if f == nil || n == 0 {
		return
	}
	if f.issues == nil {
		f.issues = make(map[poIssue]int)
	}
	f.issues[poIssue{category, rule, level}] += n
}

func (f *poFileResult) countFindings(category string, findings FormatFindings) {
	if f == nil {
		return
	}
	for _, finding := range findings.items {
		f.count(category, finding.Rule, finding.Level, 1)
	}
}

// Keep the catalog open through deferred Unicode review and core checks.
// Only the outer input loop records a file, in the existing check order.
func (s *checkSession) checkDirectPO(locale, path string) CheckResult {
	result := s.checkPoFileWithPrompt(locale, true, "", &FileRevision{File: path})
	// A disabled or failed comparison still needs static Unicode review.
	result = result.Merge(s.drainUnicode())
	if flag.Core() {
		result = result.Merge(s.checkCorePoFile(locale, path))
	}
	return result
}
