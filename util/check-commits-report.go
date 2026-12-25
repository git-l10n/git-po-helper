package util

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	log "github.com/sirupsen/logrus"
)

// The CLI formatter and diagnostic writers share the active command.
// Start tracking before range setup, which can itself emit warnings.
var reportingCheck atomic.Pointer[CheckInvocation]

func (inv *CheckInvocation) trackWarnings() func() {
	inv.hasWarnings.Store(false)
	previous := reportingCheck.Swap(inv)
	return func() { reportingCheck.Store(previous) }
}

// Keep the first stdout failure, but let logrus and MultiWriter continue
// rendering the independent preview. finishReport checks the error once
// all report producers have returned.
type reportWriter struct {
	mu  sync.Mutex
	out io.Writer
	err error
}

func (w *reportWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err == nil {
		n, err := w.out.Write(b)
		if err == nil && n != len(b) {
			err = io.ErrShortWrite
		}
		w.err = err
	}
	return len(b), nil
}

// CLI reports go to stdout. Separate execution errors from findings even
// when both use log.ErrorLevel. Both loggers retain preview formatting.
func (inv *CheckInvocation) startReport() {
	logger := log.StandardLogger()
	inv.executionLog = log.New()
	inv.executionLog.SetFormatter(logger.Formatter)
	inv.executionLog.SetLevel(logger.GetLevel())
	inv.executionLog.SetOutput(logger.Out)
	inv.stdout = &reportWriter{out: os.Stdout}
	inv.reportTarget = diagnosticOutput{inv.stdout, os.Stdout}
	log.SetOutput(inv.stdout)
	refreshReportColors()
}

func (inv *CheckInvocation) stopReport() {
	if inv.executionLog != nil {
		log.SetOutput(inv.executionLog.Out)
		inv.executionLog = nil
		inv.stdout = nil
		inv.reportTarget = inv.errorTarget
	}
}

func executionLog() *log.Logger {
	if inv := reportingCheck.Load(); inv != nil && inv.executionLog != nil {
		return inv.executionLog
	}
	return log.StandardLogger()
}

// NoteReportLevel records a displayed diagnostic after level filtering.
func NoteReportLevel(level log.Level) {
	if level == log.WarnLevel {
		if inv := reportingCheck.Load(); inv != nil {
			inv.hasWarnings.Store(true)
		}
	}
}

// Keep presentation state separate from the check results and coverage.
type rangeReport struct {
	preview            *MarkdownPreview
	sectionNumber      int
	pass, fail, syntax int
	reviews            map[string]*pathReview
	patterns           map[catalogRevision]string
	failures           []string
}

type pathReview struct {
	commits map[string]bool
	final   bool
	reason  string
}

func newRangeReport() *rangeReport {
	return &rangeReport{reviews: make(map[string]*pathReview), patterns: make(map[catalogRevision]string)}
}

// The report uses regular English plurals for all of these counts.
func reportCount(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func (r *rangeReport) review(path, stage, commit, reason string) {
	v := r.reviews[path]
	if v == nil {
		v = &pathReview{commits: make(map[string]bool), reason: reason}
		r.reviews[path] = v
	}
	if stage == "final" {
		v.final = true
	} else {
		v.commits[commit] = true
	}
}

func sharedPatternFix(items []diagnostic) []diagnosticDetail {
	var fix diagnosticDetail
	count := 0
	for _, item := range items {
		details := item.Details
		if len(details) == 0 || details[len(details)-1].Label != "Fix" {
			continue
		}
		last := details[len(details)-1]
		if count > 0 && !samePatternFix(last.Lines, fix.Lines) {
			return nil
		}
		fix = last
		count++
	}
	if count < 2 {
		return nil
	}
	for i, item := range items {
		details := item.Details
		if len(details) > 0 && details[len(details)-1].Label == "Fix" {
			items[i].Details = details[:len(details)-1]
		}
	}
	return []diagnosticDetail{fix}
}

// Format the same event for each destination without repeating checks.
func renderRange(render func(io.Writer, reportFormat)) {
	out := log.StandardLogger().Out
	inv := reportingCheck.Load()
	if inv != nil && inv.ReportFormat == "text" {
		render(out, plainText)
		if inv.MarkdownPreview != nil {
			render(inv.MarkdownPreview, markdown)
		}
	} else {
		if p := activePreview(); p != nil {
			out = io.MultiWriter(out, p)
		}
		render(out, markdown)
	}
}

type sectionBody func(reportFormat) string

func (r *rangeReport) section(title string, body sectionBody) bool {
	if !log.IsLevelEnabled(log.InfoLevel) {
		return false
	}
	reportMu.Lock()
	defer reportMu.Unlock()
	refreshReportColors()
	if r.preview != nil && title != "Summary" {
		r.preview.begin()
	}
	r.sectionNumber++
	renderRange(func(out io.Writer, f reportFormat) {
		if r.sectionNumber > 1 {
			fmt.Fprintln(out)
		}
		marker := ""
		if f == markdown {
			marker = "### "
		}
		fmt.Fprintf(out, "%s%s%d. %s%s\n\n", colorBold, marker, r.sectionNumber, title, colorReset)
		if body != nil {
			fmt.Fprintln(out, strings.TrimRight(body(f), "\n"))
		}
	})
	return true
}

func (r *rangeReport) finish(p *prCoverage, checked int, paths string, result CheckResult) {
	if len(r.reviews) > 0 && !log.IsLevelEnabled(log.DebugLevel) && log.IsLevelEnabled(log.WarnLevel) {
		NoteReportLevel(log.WarnLevel)
		renderRange(func(out io.Writer, f reportFormat) {
			files := f.table("lrll", "File", "Commits", "In final changes", "Reason")
			for _, name := range slices.Sorted(maps.Keys(r.reviews)) {
				v := r.reviews[name]
				final := "No"
				if v.final {
					final = "Yes"
				}
				reason := strings.TrimSuffix(v.reason, " requires review")
				if f == markdown {
					reason = mdText(reason)
				} else {
					reason = runnerText(diagnosticLine(reason))
				}
				files.add(f.code(name), len(v.commits), final, reason)
			}
			fmt.Fprintf(out, "\n⚠️ %s (%s)\n\n%s\n", f.bold("WARNING — Files requiring review"), f.code("tree.review-required"), files.String())
		})
	}
	if r.syntax > 0 {
		log.Infof("msgfmt: %s passed", reportCount(r.syntax, "check"))
	}
	stats := r.translations(p.session.regressions)
	for _, reason := range p.incomplete {
		executionLog().Errorf("Incomplete range coverage: %s", reason)
	}
	inv := p.session.invocation
	status := inv.resultLine(result)
	internal := inv == nil || inv.ReportFormat == ""
	summaryBody := func(f reportFormat, includeResult bool) string {
		summary := f.table("ll", "Check", "Result")
		summary.add("Range coverage", fmt.Sprintf("%d of %s checked, %s", checked, reportCount(p.total, "commit"), paths))
		summary.add("Commits", fmt.Sprintf("%d passed, %d failed", r.pass, r.fail))
		if stats.languages > 0 {
			summary.add("Translation coverage", fmt.Sprintf("%s, %d new, %d fully translated", reportCount(stats.languages, "language"), stats.newFiles, stats.complete))
		}
		if stats.compared > 0 {
			summary.add("Translation changes", fmt.Sprintf("+%d / -%d / %d modified", stats.added, stats.removed, stats.modified))
			summary.add("Translation regressions", fmt.Sprintf("%d lost, %d new-fuzzy, %d now-source", stats.lost, stats.fuzzy, stats.source))
		}
		if len(r.reviews) > 0 {
			summary.add("Files requiring review", len(r.reviews))
		}
		var body strings.Builder
		body.WriteString(summary.String())
		if len(r.failures) > 0 {
			body.WriteString("\n" + f.bold("Failures") + "\n\n")
			for _, failure := range r.failures {
				fmt.Fprintf(&body, "- %s\n", f.code(failure))
			}
		}
		if includeResult {
			body.WriteString("\n" + status)
		}
		return body.String()
	}
	if r.preview != nil && log.IsLevelEnabled(log.InfoLevel) {
		r.preview.setSummary(r.sectionNumber+1, summaryBody(markdown, false)+"\n")
		// Internal callers have no CLI finishReport step.
		if internal {
			r.preview.finish(status)
		}
	}
	shown := r.section("Summary", func(f reportFormat) string { return summaryBody(f, internal) })
	if inv != nil {
		inv.SummaryShown = shown
	}
}

// git-po's .github/workflows/l10n.yml matches the exact final preview line
// against the exit code. Keep these strings stable. Any change requires
// updating that workflow and test/t0049-check-commits-markdown.sh together.
const (
	resultLinePassed             = "✅ Result: PASSED"
	resultLinePassedWithWarnings = "✅ Result: PASSED WITH WARNINGS"
	resultLineFailed             = "❌ Result: FAILED"
	resultLineIncomplete         = "❌ Result: INCOMPLETE"
)

func (inv *CheckInvocation) resultLine(result CheckResult) string {
	switch result {
	case CheckFailed:
		return resultLineFailed
	case CheckError:
		return resultLineIncomplete
	}
	if inv != nil && inv.hasWarnings.Load() {
		return resultLinePassedWithWarnings
	}
	return resultLinePassed
}

func (inv *CheckInvocation) savePreview(result CheckResult) CheckResult {
	if p := inv.MarkdownPreview; p != nil {
		if log.IsLevelEnabled(log.InfoLevel) {
			p.finish(inv.resultLine(result))
		}
		if p.Path != "" {
			if err := os.WriteFile(p.Path, []byte(p.String()), 0600); err != nil {
				executionLog().Errorf("cannot write Markdown preview: %v", err)
				return CheckError
			}
		}
	}
	return result
}

// Publish the result after the preview write, which can itself fail.
// If only the final stdout write fails, rebuild the preview with the
// longer INCOMPLETE result and reapply the character limit.
func (inv *CheckInvocation) finishReport(result CheckResult) CheckResult {
	if inv.stdout != nil && inv.stdout.err != nil {
		executionLog().Errorf("cannot write report to stdout: %v", inv.stdout.err)
		return inv.savePreview(CheckError)
	}
	result = inv.savePreview(result)
	if log.IsLevelEnabled(log.InfoLevel) {
		out := log.StandardLogger().Out
		if inv.SummaryShown {
			fmt.Fprintln(out)
		}
		// Keep the result last, just as in the Markdown preview.
		fmt.Fprintln(out, inv.resultLine(result))
	} else if result == CheckFailed {
		// Keep the quiet-mode failure marker with the findings.
		log.Error("check-commits command failed")
	}
	if inv.stdout != nil && inv.stdout.err != nil {
		executionLog().Errorf("cannot write report to stdout: %v", inv.stdout.err)
		if result != CheckError {
			return inv.savePreview(CheckError)
		}
	}
	return result
}
