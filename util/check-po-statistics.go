package util

import "strings"

// Each column totals independently. A disabled comparison contributes
// nothing, but an unavailable measurement makes its total unknown.
const (
	unknownStat   = -1
	notApplicable = -2
)

type poComparison struct{ missing, extra int }

type coreCoverage struct {
	total, missing int
	stats          *PoStats
}

func (c *coreCoverage) measure(pot, source *GettextPO) {
	*c = coreCoverage{missing: unknownStat}
	if len(pot.Entries) == 0 && len(pot.HeaderEntry.MsgStr) == 0 {
		c.total = unknownStat
		return
	}
	byKey := make(map[string]*GettextEntry)
	if source != nil {
		for i, entry := range source.Entries {
			if entry.Obsolete || entry.MsgID == "" {
				continue
			}
			key := entryKey(entry)
			if _, exists := byKey[key]; exists {
				byKey[key] = nil // Present, but the translation is ambiguous.
				continue
			}
			byKey[key] = &source.Entries[i]
		}
		c.missing = 0
	}
	var matched []GettextEntry
	ambiguous := false
	for _, entry := range pot.Entries {
		if entry.Obsolete || entry.MsgID == "" {
			continue
		}
		c.total++
		if source == nil {
			continue
		}
		if original, ok := byKey[entryKey(entry)]; !ok {
			c.missing++
		} else if original == nil {
			ambiguous = true
		} else {
			matched = append(matched, *original)
		}
	}
	if source != nil && !ambiguous {
		c.stats = poEntryStats(matched)
	}
}

func translationCounts(stats *PoStats) []int {
	if stats == nil {
		return []int{unknownStat, unknownStat, unknownStat}
	}
	return []int{stats.Translated, stats.Fuzzy, stats.Untranslated}
}

func (r *poReport) statistics(f reportFormat) string {
	var files []poFileResult
	var compare, core bool
	for _, file := range r.files {
		if !file.pot {
			files = append(files, file)
			compare = compare || file.comparison != nil
			core = core || file.core != nil
		}
	}
	if len(files) == 0 {
		return ""
	}
	columns := []string{"Translated", "Fuzzy", "Untranslated"}
	if compare {
		columns = append(columns, "Missing", "Extra")
	}
	body := statisticsTable(f, files, columns, func(file poFileResult) []int {
		row := translationCounts(file.stats)
		if !compare {
			return row
		}
		if file.comparison == nil {
			return append(row, notApplicable, notApplicable)
		}
		return append(row, file.comparison.missing, file.comparison.extra)
	})
	if !core {
		return body
	}
	columns = []string{"Core total", "Translated", "Fuzzy", "Untranslated", "Missing"}
	return body + "\n" + f.bold("Core translations") + "\n\n" + statisticsTable(f, files, columns, func(file poFileResult) []int {
		c := file.core
		if c == nil {
			return []int{notApplicable, notApplicable, notApplicable, notApplicable, notApplicable}
		}
		row := append([]int{c.total}, translationCounts(c.stats)...)
		return append(row, c.missing)
	})
}

func statisticsTable(f reportFormat, files []poFileResult, columns []string, values func(poFileResult) []int) string {
	t := f.table("l"+strings.Repeat("r", len(columns)), append([]string{"File"}, columns...)...)
	add := func(label string, counts []int) {
		row := []any{label}
		for _, n := range counts {
			switch n {
			case unknownStat:
				row = append(row, "?")
			case notApplicable:
				row = append(row, "-")
			default:
				row = append(row, n)
			}
		}
		t.add(row...)
	}
	totals := make([]int, len(columns))
	for i := range totals {
		totals[i] = notApplicable
	}
	for _, file := range files {
		counts := values(file)
		add(f.code(file.path), counts)
		for i, n := range counts {
			switch {
			case n == notApplicable || totals[i] == unknownStat:
				continue
			case n == unknownStat || totals[i] == notApplicable:
				totals[i] = n
			default:
				totals[i] += n
			}
		}
	}
	if len(files) > 1 {
		add("Total", totals)
	}
	return t.String()
}
