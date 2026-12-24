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

// Range output has its own writer so log formatting and section
// boundaries do not depend on intercepting the logger's byte stream.
func rangeOutput() io.Writer {
	out := log.StandardLogger().Out
	if p := activePreview(); p != nil {
		return io.MultiWriter(out, p)
	}
	return out
}

// Number only sections that have content in this range.
func (r *rangeReport) section(title, body string) bool {
	if !log.IsLevelEnabled(log.InfoLevel) {
		return false
	}
	out := rangeOutput()
	reportMu.Lock()
	defer reportMu.Unlock()
	refreshReportColors()
	if r.preview != nil && title != "Summary" {
		r.preview.begin()
	}
	if r.sectionNumber > 0 {
		fmt.Fprintln(out)
	}
	r.sectionNumber++
	_, err := fmt.Fprintf(out, "%s### %d. %s%s\n\n", colorBold, r.sectionNumber, title, colorReset)
	if body != "" {
		_, err = fmt.Fprintln(out, strings.TrimRight(body, "\n"))
	}
	return err == nil
}

func (r *rangeReport) finish(p *prCoverage, checked int, paths string, result CheckResult) {
	if len(r.reviews) > 0 && !log.IsLevelEnabled(log.DebugLevel) && log.IsLevelEnabled(log.WarnLevel) {
		NoteReportLevel(log.WarnLevel)
		files := newReportTable("lrll", "File", "Commits", "In final changes", "Reason")
		for _, name := range slices.Sorted(maps.Keys(r.reviews)) {
			v := r.reviews[name]
			final := "No"
			if v.final {
				final = "Yes"
			}
			files.add(mdCode(name), len(v.commits), final, mdText(strings.TrimSuffix(v.reason, " requires review")))
		}
		fmt.Fprintln(rangeOutput(), "\n⚠️ **WARNING — Files requiring review** (`tree.review-required`)\n\n"+files.String())
	}
	if r.syntax > 0 {
		log.Infof("msgfmt: %s passed", reportCount(r.syntax, "check"))
	}
	stats := r.translations(p.session.regressions)
	for _, reason := range p.incomplete {
		log.Errorf("Incomplete range coverage: %s", reason)
	}
	summary := newReportTable("ll", "Check", "Result")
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
	inv := p.session.invocation
	status := inv.resultLine(result)
	var body strings.Builder
	body.WriteString(summary.String())
	if len(r.failures) > 0 {
		body.WriteString("\n**Failures**\n\n")
		for _, failure := range r.failures {
			fmt.Fprintf(&body, "- %s\n", mdCode(failure))
		}
	}
	if r.preview != nil && log.IsLevelEnabled(log.InfoLevel) {
		r.preview.finish(r.sectionNumber+1, body.String()+"\n"+status, status)
	}
	if inv == nil || !ReportSeverityIcons {
		body.WriteString("\n" + status)
	}
	shown := r.section("Summary", body.String())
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
				log.Errorf("cannot write Markdown preview: %v", err)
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
	}
	return result
}
