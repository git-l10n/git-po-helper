package util

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

// poReport belongs to one direct check-po call, even when a fixed
// template replaces its initial session. Nested checks share the file.
type poReport struct {
	files         []poFileResult
	current       *poFileResult
	callErrors    []poCallError
	grouped       bool
	hasDetails    bool
	sectionNumber int
}

func (r *poReport) section(out io.Writer, title string) {
	if r.grouped {
		r.sectionNumber++
		title = fmt.Sprintf("%d. %s", r.sectionNumber, title)
	}
	fmt.Fprintf(out, "%s\n\n", title)
}

// The first visible write opens the file, including for a log-only
// execution failure. No catalog or excerpt needs to be buffered.
type poFileWriter struct {
	io.Writer
	report *poReport
	last   *poFileResult
}

func (w *poFileWriter) Write(p []byte) (int, error) {
	if len(p) > 0 {
		w.report.hasDetails = true
	}
	if file := w.report.current; w.report.grouped && len(p) > 0 && file != nil && file != w.last {
		if w.last == nil {
			w.report.section(w.Writer, "File checks")
		} else {
			fmt.Fprintln(w.Writer)
		}
		fmt.Fprintf(w.Writer, "%s\n\n", plainText.code(file.path))
		w.last = file
	}
	return w.Writer.Write(p)
}

func (inv *CheckInvocation) startPOFiles(grouped bool) func() {
	inv.poReport.grouped = grouped
	report, errors, logger := inv.reportTarget, inv.errorTarget, log.StandardLogger().Out
	out := &poFileWriter{Writer: report.Writer, report: inv.poReport}
	inv.reportTarget.Writer, inv.errorTarget.Writer = out, out
	log.SetOutput(out)
	return func() {
		inv.reportTarget, inv.errorTarget = report, errors
		log.SetOutput(logger)
	}
}

type poCallError struct {
	path, reason string
}

func (r *poReport) callError(path, reason string) CheckResult {
	r.callErrors = append(r.callErrors, poCallError{path, reason})
	return CheckError
}

type poFileResult struct {
	path            string
	order           int // PO checks run before standalone POT checks.
	pot             bool
	result          CheckResult
	stats           *PoStats // nil if the original PO could not be parsed.
	syntaxPassed    int
	syntaxFailed    int
	issues          map[poIssue]int
	executionErrors []string
	// The fixed template is loaded once. Attribute its failure to the
	// invocation and keep the impact on every affected file.
	templateBlocked bool
}

// Execution failures are independent of policy findings, including when
// both occur in one file. The caller still merges the original status.
func (f *poFileResult) executionError(reason string) CheckResult {
	if f != nil {
		f.executionErrors = append(f.executionErrors, reason)
	}
	return CheckError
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

type poCounts struct {
	passed, failed, incomplete int
}

func (c poCounts) String() string {
	var parts []string
	for _, entry := range []struct {
		count int
		name  string
	}{{c.passed, "passed"}, {c.failed, "failed"}, {c.incomplete, "incomplete"}} {
		if entry.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", entry.count, entry.name))
		}
	}
	return strings.Join(parts, ", ")
}

type issueCounts struct{ errors, warnings int }

func (c issueCounts) String() string {
	var parts []string
	if c.errors > 0 {
		parts = append(parts, reportCount(c.errors, "error"))
	}
	if c.warnings > 0 {
		parts = append(parts, reportCount(c.warnings, "warning"))
	}
	return strings.Join(parts, ", ")
}

type poSummary struct {
	files, syntax poCounts
	totals        issueCounts
	byCategory    map[string]issueCounts
	execution     int
	failures      []string
}

func (r *poReport) summarize(f reportFormat) poSummary {
	s := poSummary{byCategory: make(map[string]issueCounts), execution: len(r.callErrors)}
	// Keep failures in argument order even when a POT was checked last.
	failures := make([]string, len(r.files))
	for _, file := range r.files {
		switch file.result {
		case CheckPassed:
			s.files.passed++
		case CheckFailed:
			s.files.failed++
		case CheckError:
			s.files.incomplete++
		}
		s.syntax.passed += file.syntaxPassed
		s.syntax.failed += file.syntaxFailed
		s.execution += len(file.executionErrors)
		errors := make(map[string]int)
		for issue, n := range file.issues {
			c := s.byCategory[issue.category]
			switch issue.level {
			case log.ErrorLevel:
				c.errors += n
				s.totals.errors += n
				errors[issue.category] += n
			case log.WarnLevel:
				c.warnings += n
				s.totals.warnings += n
			default:
				continue
			}
			s.byCategory[issue.category] = c
		}
		if file.result == CheckPassed {
			continue
		}
		var reasons []string
		for _, category := range slices.Sorted(maps.Keys(errors)) {
			reasons = append(reasons, reportCount(errors[category], category+" issue"))
		}
		if n := len(file.executionErrors); n > 0 {
			reasons = append(reasons, reportCount(n, "execution error")+" ("+strings.Join(file.executionErrors, ", ")+")")
		}
		if file.templateBlocked {
			reasons = append(reasons, "shared template unavailable")
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "check failed")
		}
		failures[file.order] = f.code(file.path) + ": " + strings.Join(reasons, ", ")
	}
	s.failures = slices.DeleteFunc(failures, func(line string) bool { return line == "" })
	for _, failure := range r.callErrors {
		reason := failure.reason
		if failure.path != "" {
			reason += ", " + f.code(failure.path)
		}
		s.failures = append(s.failures, "Invocation: 1 execution error ("+reason+")")
	}
	return s
}

func (s poSummary) body(f reportFormat) string {
	t := f.table("ll", "Check", "Result")
	if n := s.files.passed + s.files.failed + s.files.incomplete; n > 0 {
		t.add("Files", fmt.Sprintf("%d checked, %s", n, s.files))
	}
	if s.syntax != (poCounts{}) {
		t.add("Syntax", s.syntax)
	}
	if s.totals.errors > 0 {
		t.add("Errors", s.totals.errors)
	}
	if s.totals.warnings > 0 {
		t.add("Warnings", s.totals.warnings)
	}
	if s.execution > 0 {
		t.add("Execution errors", s.execution)
	}
	for _, category := range slices.Sorted(maps.Keys(s.byCategory)) {
		label := strings.ToUpper(category[:1]) + category[1:]
		t.add(label+" checks", s.byCategory[category])
	}
	var body strings.Builder
	body.WriteString(t.String())
	if len(s.failures) > 0 {
		body.WriteString("\n" + f.bold("Failures") + "\n\n")
		for _, failure := range s.failures {
			fmt.Fprintf(&body, "- %s\n", failure)
		}
	}
	return body.String()
}

func (r *poReport) statistics(f reportFormat) string {
	t := f.table("lrrr", "File", "Translated", "Fuzzy", "Untranslated")
	add := func(label string, stats *PoStats) {
		if stats == nil {
			t.add(label, "?", "?", "?")
			return
		}
		t.add(label, stats.Translated, stats.Fuzzy, stats.Untranslated)
	}
	total := new(PoStats)
	n := 0
	for _, file := range r.files {
		if file.pot {
			continue
		}
		n++
		add(f.code(file.path), file.stats)
		if file.stats == nil {
			total = nil
		} else if total != nil {
			total.Translated += file.stats.Translated
			total.Fuzzy += file.stats.Fuzzy
			total.Untranslated += file.stats.Untranslated
		}
	}
	if n == 0 {
		return ""
	}
	if n > 1 {
		add("Total", total)
	}
	return t.String()
}

func (inv *CheckInvocation) finishPOReport(result CheckResult) {
	r := inv.poReport
	s := r.summarize(plainText)
	if s.totals.warnings > 0 {
		inv.hasWarnings.Store(true)
	}
	needsSpace := r.hasDetails || len(r.callErrors) > 0
	section := func(title, body string) {
		if needsSpace {
			fmt.Fprintln(inv.reportTarget)
		}
		r.section(inv.reportTarget, title)
		fmt.Fprint(inv.reportTarget, body)
		needsSpace = true
	}
	if stats := r.statistics(plainText); stats != "" {
		section("Translation statistics", stats)
	}
	if len(r.files) != 1 || result != CheckPassed || inv.hasWarnings.Load() {
		section("Summary", s.body(plainText))
	}
	if needsSpace {
		fmt.Fprintln(inv.reportTarget)
	}
	fmt.Fprintln(inv.reportTarget, inv.resultLine(result))
	inv.SummaryShown = true
}
