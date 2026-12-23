package util

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

func (c translationCoverage) String() string {
	return fmt.Sprintf("missing=%d fuzzy=%d empty=%d partial=%d complete=%d unknown=%d extra=%d rewritten=%d",
		c.states[translationMissing], c.states[translationFuzzy], c.states[translationEmpty], c.states[translationPartial], c.states[translationComplete], c.states[translationUnknown], c.extra, c.rewritten)
}

func (task *regressionTask) verboseStats(prompt string) {
	d := task.delta
	if d == nil {
		return
	}

	if !d.currentOnly {
		log.Infof("%s Translation coverage (base): %s", prompt, d.before)
	}
	log.Infof("%s Translation coverage (head): %s", prompt, d.after)
	if d.currentOnly {
		return
	}
	if d.before.states[translationUnknown]+d.after.states[translationUnknown] == 0 {
		log.Tracef("%s Translation matrix (base) -> (head): %v", prompt, d.matrix)
	} else {
		log.Infof("%s Full translation matrix unavailable", prompt)
	}
	log.Infof("%s Translation changes: added=%d removed=%d modified=%d unchanged=%d", prompt, d.added, d.removed, d.modified, d.unchanged)
	if len(d.findings) != 0 {
		log.Infof("%s Translation regressions: lost=%d new-fuzzy=%d now-source=%d", prompt, d.lost, d.newFuzzy, d.nowSource)
	}
}

type translationTotals struct {
	languages, newFiles, complete, compared int
	edits, added, removed, modified         int
	lost, fuzzy, source                     int
}

func (c translationCoverage) incomplete() string {
	var fields []string
	for state, name := range []string{"missing", "fuzzy", "empty", "partial", "", "unknown"} {
		if count := c.states[state]; name != "" && count > 0 {
			fields = append(fields, fmt.Sprintf("%s=%d", name, count))
		}
	}
	return strings.Join(fields, " ")
}

func (r *rangeReport) translations(tasks map[string]*regressionTask) translationTotals {
	var t translationTotals
	if len(tasks) == 0 {
		return t
	}
	names := slices.Sorted(maps.Keys(tasks))
	var table, details, rules strings.Builder
	hasReview := false
	const row = "  %-8s %5v %15v %15v %6v %7v %8v %5v\n"
	fmt.Fprintf(&table, row, "Language", "Edits", "Complete (base)", "Complete (head)", "Added", "Removed", "Modified", "Warn")
	const ruleRow = "  %-10s %6v %10v %11v\n"
	for _, name := range names {
		task := tasks[name]
		d := task.delta
		language := diagnosticLine(strings.TrimSuffix(path.Base(name), ".po"))
		t.edits += task.edits
		if d == nil {
			fmt.Fprintf(&table, row, language, task.edits, "-", "-", "-", "-", "-", "-")
			fmt.Fprintf(&details, "  %s: comparison unavailable\n", language)
			continue
		}
		t.languages++
		hasReview = hasReview || d.review != ""
		var base, added, removed, modified, warn any = d.before.states[translationComplete], d.added, d.removed, d.modified, d.newFuzzy + d.nowSource
		if d.currentOnly {
			base, added, removed, modified, warn = "?", "-", "-", "-", "-"
			if task.oldOID == "" {
				base = "new"
				t.newFiles++
			}
		}
		fmt.Fprintf(&table, row, language, task.edits, base, d.after.states[translationComplete], added, removed, modified, warn)
		if rest := d.after.incomplete(); rest != "" {
			fmt.Fprintf(&details, "  %s (head): %s\n", language, rest)
		} else {
			t.complete++
		}
		if d.currentOnly {
			continue
		}
		t.compared++
		t.added += d.added
		t.removed += d.removed
		t.modified += d.modified
		t.lost += d.lost
		t.fuzzy += d.newFuzzy
		t.source += d.nowSource
		if len(d.findings) > 0 {
			if rules.Len() == 0 {
				fmt.Fprintf(&rules, ruleRow, "Language", "Lost", "New-fuzzy", "Now-source")
			}
			fmt.Fprintf(&rules, ruleRow, language, d.lost, d.newFuzzy, d.nowSource)
		}
	}
	if t.compared > 0 {
		fmt.Fprintf(&table, row, "Total", t.edits, "-", "-", t.added, t.removed, t.modified, t.fuzzy+t.source)
	} else {
		fmt.Fprintf(&table, row, "Total", t.edits, "-", "-", "-", "-", "-", "-")
	}
	r.section("Translation statistics", table.String()+details.String())
	if log.IsLevelEnabled(log.DebugLevel) {
		for _, name := range names {
			task := tasks[name]
			task.verboseStats(catalogPrompt(path.Base(name), task.head))
		}
	}
	if rules.Len() > 0 {
		fmt.Fprintf(&rules, ruleRow, "Total", t.lost, t.fuzzy, t.source)
		rules.WriteByte('\n')
		if t.lost > 0 {
			rules.WriteString("  Lost (error): A translation or plural form was cleared. Restore it.\n")
		}
		if t.fuzzy > 0 {
			rules.WriteString("  New-fuzzy (warning): A complete translation is now marked fuzzy. Review it.\n")
		}
		if t.source > 0 {
			rules.WriteString("  Now-source (warning): A translation or plural form changed to match the source.\n")
			rules.WriteString("  Check whether keeping the original wording was intentional.\n")
		}
		rules.WriteByte('\n')
		r.section("Translation regressions", rules.String())
	} else if hasReview {
		r.section("Translation review", "")
	}
	for _, name := range names {
		task := tasks[name]
		d := task.delta
		if d == nil {
			continue
		}
		prompt := catalogPrompt(path.Base(name), task.head)
		if d.review != "" {
			r.failures = append(r.failures, name+": review_required")
			reportDiagnostics("", log.ErrorLevel, reportAlways, prompt, []diagnostic{{Message: "review_required: " + d.review + "; verify the plural forms before merging."}})
		}
		if d.lost > 0 {
			r.failures = append(r.failures, fmt.Sprintf("%s: %d lost", name, d.lost))
		}
		task.reportRule(prompt, "translation.lost", log.ErrorLevel)
	}
	for _, name := range names {
		task := tasks[name]
		if task.delta == nil {
			continue
		}
		prompt := catalogPrompt(path.Base(name), task.head)
		if task.delta.unavailable != "" {
			reportDiagnostics("", log.WarnLevel, reportFiltered, prompt, []diagnostic{{Message: "Comparison unavailable in part: " + task.delta.unavailable}})
		}
		task.reportRule(prompt, "translation.new-fuzzy", log.WarnLevel)
		task.reportRule(prompt, "translation.now-source", log.WarnLevel)
	}
	return t
}

func (task *regressionTask) reportRule(prompt, rule string, level log.Level) {
	const examples = 5
	var items []diagnostic
	skipped := 0
	for _, f := range task.delta.findings {
		if f.rule != rule {
			continue
		}
		if level == log.WarnLevel && !log.IsLevelEnabled(log.DebugLevel) && len(items) >= examples {
			skipped++
			continue
		}
		message := fmt.Sprintf("%s (base):%d (head):%d", f.rule, f.beforeLine, f.afterLine)
		if len(f.forms) > 0 {
			message += fmt.Sprintf(" forms=%v", f.forms)
		}
		var lines []string
		if f.key.hasContext {
			lines = append(lines, fmt.Sprintf("msgctxt=%q", truncateMsgid(f.key.context, 60)))
		}
		lines = append(lines, fmt.Sprintf("msgid=%q", truncateMsgid(f.key.id, 100)))
		items = append(items, diagnostic{Message: message, Details: []diagnosticDetail{{Lines: lines}}})
	}
	var advice []diagnosticDetail
	if skipped > 0 {
		advice = []diagnosticDetail{{Lines: []string{fmt.Sprintf("... %d more %s (use -v to show all)", skipped, rule)}}}
	}
	reportDiagnostics("", level, reportFiltered, prompt, items, advice...)
}
