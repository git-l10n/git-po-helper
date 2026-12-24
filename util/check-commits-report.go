package util

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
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

// Only a CLI check with a resolved range produces a report. Leave setup
// errors on stderr, then separate tool failures from check findings even
// when both use log.ErrorLevel. Both loggers retain preview formatting.
func (inv *CheckInvocation) startReport() {
	logger := log.StandardLogger()
	inv.executionLog = log.New()
	inv.executionLog.SetFormatter(logger.Formatter)
	inv.executionLog.SetLevel(logger.GetLevel())
	inv.executionLog.SetOutput(logger.Out)
	log.SetOutput(os.Stdout)
}

func (inv *CheckInvocation) stopReport() {
	if inv.executionLog != nil {
		log.SetOutput(inv.executionLog.Out)
		inv.executionLog = nil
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
		if count > 0 && !slices.Equal(last.Lines, fix.Lines) {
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
	summaryBody := func(f reportFormat) string {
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
		if inv == nil || inv.ReportFormat == "" {
			body.WriteString("\n" + status)
		}
		return body.String()
	}
	if r.preview != nil && log.IsLevelEnabled(log.InfoLevel) {
		body := summaryBody(markdown)
		if inv != nil && inv.ReportFormat != "" {
			body += "\n" + status
		}
		r.preview.finish(r.sectionNumber+1, body, status)
	}
	shown := r.section("Summary", summaryBody)
	if inv != nil {
		inv.SummaryShown = shown
	}
}

func (inv *CheckInvocation) resultLine(result CheckResult) string {
	status := "✅ Result: PASSED"
	if result == CheckFailed {
		status = "❌ Result: FAILED"
	} else if result == CheckError {
		status = "❌ Result: INCOMPLETE"
	} else if inv != nil && inv.hasWarnings.Load() {
		status = "✅ Result: PASSED WITH WARNINGS"
	}
	return status
}

// Publish the result after the preview write, which can itself fail.
func (inv *CheckInvocation) finishReport(result CheckResult) CheckResult {
	visible := log.IsLevelEnabled(log.InfoLevel)
	if p := inv.MarkdownPreview; p != nil {
		if visible && !inv.SummaryShown {
			p.finishUnnumbered(inv.resultLine(result))
		}
		if p.Path != "" {
			if err := os.WriteFile(p.Path, []byte(p.String()), 0600); err != nil {
				executionLog().Errorf("cannot write Markdown preview: %v", err)
				result = CheckError
			}
		}
	}
	if visible {
		out := log.StandardLogger().Out
		if inv.SummaryShown {
			fmt.Fprintln(out)
		}
		fmt.Fprintln(out, inv.resultLine(result))
	} else if result == CheckFailed {
		// Keep the quiet-mode failure marker with the findings.
		log.Error("check-commits command failed")
	}
	return result
}
