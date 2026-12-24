package util

import (
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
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

// Keep ordinary locale names readable in both tables and lists.
var plainLanguage = regexp.MustCompile(`^[a-zA-Z]+(?:[_-][a-zA-Z0-9]+)*$`)

func (f reportFormat) language(name string) string {
	lang := strings.TrimSuffix(path.Base(name), ".po")
	if !plainLanguage.MatchString(lang) {
		return f.code(lang)
	}
	return lang
}

func (r *rangeReport) translations(tasks map[string]*regressionTask) translationTotals {
	var t translationTotals
	if len(tasks) == 0 {
		return t
	}
	names := slices.Sorted(maps.Keys(tasks))
	hasReview := false
	for _, name := range names {
		task := tasks[name]
		t.edits += task.edits
		d := task.delta
		if d == nil {
			continue
		}
		t.languages++
		hasReview = hasReview || d.review != ""
		if d.after.incomplete() == "" {
			t.complete++
		}
		if d.currentOnly {
			if task.oldOID == "" {
				t.newFiles++
			}
			continue
		}
		t.compared++
		t.added += d.added
		t.removed += d.removed
		t.modified += d.modified
		t.lost += d.lost
		t.fuzzy += d.newFuzzy
		t.source += d.nowSource
	}
	r.section("Translation statistics", func(f reportFormat) string {
		var details strings.Builder
		table := f.table("lrrrrrrr", "Language", "Edits", "Complete (base)", "Complete (head)", "Added", "Removed", "Modified", "Warn")
		for _, name := range names {
			task := tasks[name]
			d := task.delta
			language := f.language(name)
			if d == nil {
				table.add(language, task.edits, "-", "-", "-", "-", "-", "-")
				fmt.Fprintf(&details, "- %s: comparison unavailable\n", language)
				continue
			}
			var base, added, removed, modified, warn any = d.before.states[translationComplete], d.added, d.removed, d.modified, d.newFuzzy + d.nowSource
			if d.currentOnly {
				base, added, removed, modified, warn = "?", "-", "-", "-", "-"
				if task.oldOID == "" {
					base = "new"
				}
			}
			table.add(language, task.edits, base, d.after.states[translationComplete], added, removed, modified, warn)
			if rest := d.after.incomplete(); rest != "" {
				fmt.Fprintf(&details, "- %s (head): %s\n", language, rest)
			}
		}
		if t.compared > 0 {
			table.add("Total", t.edits, "-", "-", t.added, t.removed, t.modified, t.fuzzy+t.source)
		} else {
			table.add("Total", t.edits, "-", "-", "-", "-", "-", "-")
		}
		return table.String() + "\n" + details.String()
	})
	if log.IsLevelEnabled(log.DebugLevel) {
		for _, name := range names {
			task := tasks[name]
			task.verboseStats(catalogPrompt(path.Base(name), task.head))
		}
	}
	if t.lost+t.fuzzy+t.source > 0 {
		r.section("Translation regressions", func(f reportFormat) string {
			rules := f.table("lrrr", "Language", "Lost", "New-fuzzy", "Now-source")
			for _, name := range names {
				if d := tasks[name].delta; d != nil && !d.currentOnly && len(d.findings) > 0 {
					rules.add(f.language(name), d.lost, d.newFuzzy, d.nowSource)
				}
			}
			rules.add("Total", t.lost, t.fuzzy, t.source)
			return rules.String()
		})
	} else if hasReview {
		r.section("Translation review", nil)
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
			reportDiagnostics("Plural forms", log.ErrorLevel, reportAlways, prompt, []diagnostic{{Message: "review_required: " + d.review + "; verify the plural forms before merging."}})
		}
		if d.lost > 0 {
			r.failures = append(r.failures, fmt.Sprintf("%s: %d lost", name, d.lost))
		}
	}
	for _, group := range []struct {
		rule, title, description string
		level                    log.Level
		total                    int
	}{
		{"translation.lost", "Lost", "A translation or plural form was cleared. Restore it.", log.ErrorLevel, t.lost},
		{"translation.new-fuzzy", "New-fuzzy", "A complete translation is now marked fuzzy. Review it.", log.WarnLevel, t.fuzzy},
		{"translation.now-source", "Now-source", "A translation or plural form changed to match the source.\nCheck whether keeping the original wording was intentional.", log.WarnLevel, t.source},
	} {
		if group.total == 0 || !log.IsLevelEnabled(group.level) {
			continue
		}
		NoteReportLevel(group.level)
		renderRange(func(out io.Writer, f reportFormat) {
			fmt.Fprintf(out, "\n%s %s (%s)\n\n%s\n", sectionIcon(group.level), f.bold(strings.ToUpper(group.level.String())+" — "+group.title), f.code(group.rule), group.description)
		})
		for _, name := range names {
			task := tasks[name]
			if task.delta != nil {
				task.reportRule(path.Base(name), group.rule, group.level)
			}
		}
	}
	for _, name := range names {
		task := tasks[name]
		if task.delta != nil && task.delta.unavailable != "" {
			reportDiagnostics("Translation comparison", log.WarnLevel, reportFiltered, catalogPrompt(path.Base(name), task.head), []diagnostic{{Message: "Comparison unavailable in part: " + task.delta.unavailable}})
		}
	}
	return t
}

func (task *regressionTask) reportRule(prompt, rule string, level log.Level) {
	renderRange(func(out io.Writer, format reportFormat) {
		const examples = 5
		var lines []string
		count := 0
		for _, f := range task.delta.findings {
			if f.rule != rule {
				continue
			}
			count++
			if level == log.WarnLevel && !log.IsLevelEnabled(log.DebugLevel) && len(lines) >= examples {
				continue
			}
			msg := fmt.Sprintf("- (base):%d → (head):%d", f.beforeLine, f.afterLine)
			if len(f.forms) > 0 {
				msg += " " + format.code(fmt.Sprintf("forms=%v", f.forms))
			}
			if f.key.hasContext {
				msg += " " + format.code(fmt.Sprintf("msgctxt=%q", truncateMsgid(f.key.context, 60)))
			}
			msg += " " + format.code(fmt.Sprintf("msgid=%q", truncateMsgid(f.key.id, 100)))
			lines = append(lines, msg)
		}
		if count == 0 {
			return
		}
		fmt.Fprintf(out, "\n%s\n\n%s\n", format.bold(format.code(prompt)+" — "+reportCount(count, level.String())), strings.Join(lines, "\n"))
		if skipped := count - len(lines); skipped > 0 {
			line := fmt.Sprintf("%d more %s. Use %s to show all.", skipped, rule, format.code("-v"))
			if format == markdown {
				line = "*" + line + "*"
			}
			fmt.Fprintf(out, "\n%s\n", line)
		}
	})
}
