package util

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Keep presentation state separate from the check results and coverage.
type rangeReport struct {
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

func (v *pathReview) scope() string {
	if len(v.commits) == 0 {
		return "final changes only"
	}
	history := reportCount(len(v.commits), "commit")
	if v.final {
		return history + ", present in final changes"
	}
	return history + ", history only"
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

// Number only sections that have content in this range.
func (r *rangeReport) section(title, body string) bool {
	if !log.IsLevelEnabled(log.InfoLevel) {
		return false
	}
	out := log.StandardLogger().Out
	reportMu.Lock()
	defer reportMu.Unlock()
	refreshReportColors()
	if r.sectionNumber > 0 {
		fmt.Fprintln(out)
	}
	r.sectionNumber++
	_, err := fmt.Fprintf(out, "%s%d. %s%s\n", colorBold, r.sectionNumber, title, colorReset)
	if body != "" {
		_, err = fmt.Fprintln(out, strings.TrimSuffix(body, "\n"))
	}
	return err == nil
}

func (r *rangeReport) finish(p *prCoverage, checked int, paths string, result CheckResult) {
	if !log.IsLevelEnabled(log.DebugLevel) {
		for _, path := range slices.Sorted(maps.Keys(r.reviews)) {
			v := r.reviews[path]
			log.Warnf("%s %q: %s (%s)", treeReview, path, v.reason, v.scope())
		}
	}
	if r.syntax > 0 {
		log.Infof("msgfmt: %s passed", reportCount(r.syntax, "check"))
	}
	stats := r.translations(p.session.regressions)
	for _, reason := range p.incomplete {
		log.Errorf("Incomplete range coverage: %s", reason)
	}
	var summary strings.Builder
	fmt.Fprintf(&summary, "  Range coverage: %d of %s checked, %s\n", checked, reportCount(p.total, "commit"), paths)
	fmt.Fprintf(&summary, "  Commits: %d passed, %d failed\n", r.pass, r.fail)
	for _, failure := range r.failures {
		fmt.Fprintf(&summary, "  - %s\n", diagnosticLine(failure))
	}
	if stats.languages > 0 {
		fmt.Fprintf(&summary, "  Translations: %s, %d new, %d fully translated\n", reportCount(stats.languages, "language"), stats.newFiles, stats.complete)
	}
	if stats.compared > 0 {
		fmt.Fprintf(&summary, "  Regressions: %d lost, %d new-fuzzy, %d now-source\n", stats.lost, stats.fuzzy, stats.source)
	}
	if len(r.reviews) > 0 {
		fmt.Fprintf(&summary, "  Files requiring review: %d\n", len(r.reviews))
	}
	status := "✅ Result: PASSED"
	if result == CheckFailed {
		status = "❌ Result: FAILED"
	} else if result == CheckError {
		status = "❌ Result: INCOMPLETE"
	}
	summary.WriteString("  " + status)
	shown := r.section("Summary", summary.String())
	if inv := p.session.invocation; inv != nil {
		inv.SummaryShown = shown
	}
}
