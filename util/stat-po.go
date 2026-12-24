// Package util provides PO file report statistics.
package util

import (
	"fmt"
	"os"
	"strings"
)

// PoStats holds statistics for a PO file.
type PoStats struct {
	Translated   int // Entries with non-empty translation, not fuzzy, not same as msgid
	Untranslated int // Entries with empty msgstr
	Same         int // Entries where msgstr equals msgid (suspect untranslated)
	Fuzzy        int // Entries with fuzzy flag
	Obsolete     int // Obsolete entries (#~ format)
}

// Total returns the sum of Translated, Untranslated, and Fuzzy (excludes Obsolete and Same).
func (s *PoStats) Total() int {
	return s.Translated + s.Untranslated + s.Fuzzy
}

// getPoStatsFromGettextJSON computes PoReportStats from GettextJSON entries.
func getPoStatsFromGettextJSON(j *GettextJSON) *PoStats {
	if j == nil {
		return &PoStats{}
	}
	return poEntryStats(j.Entries)
}

func poEntryStats(entries []GettextEntry) *PoStats {
	stats := &PoStats{}
	for _, e := range entries {
		if e.MsgID == "" {
			continue
		}
		if e.Obsolete {
			stats.Obsolete++
			continue
		}
		hasTranslation := false
		msgstrValue := ""
		for _, s := range e.MsgStr {
			if s != "" {
				hasTranslation = true
				break
			}
		}
		if len(e.MsgStr) > 0 {
			msgstrValue = e.MsgStr[0]
		}
		if e.Fuzzy {
			stats.Fuzzy++
			continue
		}
		if !hasTranslation {
			stats.Untranslated++
			continue
		}
		if msgstrValue == e.MsgID {
			stats.Same++
			stats.Translated++
			continue
		}
		stats.Translated++
	}
	return stats
}

// GetPoStats reads a PO or gettext JSON file and returns entry statistics.
// Uses LoadFileToGettextJSON for unified loading (same interface as msg-select, msg-cat, compare).
func GetPoStats(file string) (*PoStats, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", file, err)
	}
	j, err := LoadFileToGettextJSON(data, file)
	if err != nil {
		return nil, err
	}
	return getPoStatsFromGettextJSON(j), nil
}

// GetPoEntryCount returns the number of content entries in a PO or gettext
// JSON file, excluding the header entry.
func GetPoEntryCount(file string) (int, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, fmt.Errorf("failed to read %s: %w", file, err)
	}
	j, err := LoadFileToGettextJSON(data, file)
	if err != nil {
		return 0, err
	}
	if j == nil {
		return 0, nil
	}
	return len(j.Entries), nil
}

// FormatMsgfmtStatistics formats stats to match msgfmt --statistics output.
// For compatibility, "same" (msgstr == msgid) is counted as translated.
func FormatMsgfmtStatistics(stats *PoStats) string {
	translated := stats.Translated + stats.Same
	var parts []string
	if translated > 0 {
		if translated == 1 {
			parts = append(parts, "1 translated message")
		} else {
			parts = append(parts, fmt.Sprintf("%d translated messages", translated))
		}
	}
	if stats.Fuzzy > 0 {
		if stats.Fuzzy == 1 {
			parts = append(parts, "1 fuzzy translation")
		} else {
			parts = append(parts, fmt.Sprintf("%d fuzzy translations", stats.Fuzzy))
		}
	}
	if stats.Untranslated > 0 {
		if stats.Untranslated == 1 {
			parts = append(parts, "1 untranslated message")
		} else {
			parts = append(parts, fmt.Sprintf("%d untranslated messages", stats.Untranslated))
		}
	}
	if len(parts) == 0 {
		return "0 translated messages.\n"
	}
	return strings.Join(parts, ", ") + ".\n"
}

// GetEntriesByState returns PO entries by state: fuzzy, untranslated, obsolete.
// When potKeys is non-nil, fuzzy and untranslated are limited to entries whose
// key exists in potKeys (i.e. present in the POT template). Obsolete entries
// are always returned regardless of potKeys.
func GetEntriesByState(poJ *GettextJSON, potKeys map[string]bool) (fuzzy, untranslated, obsolete []GettextEntry) {
	if poJ == nil {
		return nil, nil, nil
	}
	for _, e := range poJ.Entries {
		if e.MsgID == "" {
			continue
		}
		k := entryKey(e)
		if e.Obsolete {
			obsolete = append(obsolete, e)
			continue
		}
		if potKeys != nil && !potKeys[k] {
			continue
		}
		if e.Fuzzy {
			fuzzy = append(fuzzy, e)
			continue
		}
		hasTranslation := false
		for _, s := range e.MsgStr {
			if s != "" {
				hasTranslation = true
				break
			}
		}
		if !hasTranslation {
			untranslated = append(untranslated, e)
		}
	}
	return fuzzy, untranslated, obsolete
}

// FormatStatLine formats stats in one line, similar to msgfmt --statistics,
// but also includes same and obsolete. Only non-zero categories are shown.
func FormatStatLine(stats *PoStats) string {
	var parts []string
	if stats.Translated > 0 {
		if stats.Translated == 1 {
			parts = append(parts, "1 translated message")
		} else {
			parts = append(parts, fmt.Sprintf("%d translated messages", stats.Translated))
		}
	}
	if stats.Fuzzy > 0 {
		if stats.Fuzzy == 1 {
			parts = append(parts, "1 fuzzy translation")
		} else {
			parts = append(parts, fmt.Sprintf("%d fuzzy translations", stats.Fuzzy))
		}
	}
	if stats.Untranslated > 0 {
		if stats.Untranslated == 1 {
			parts = append(parts, "1 untranslated message")
		} else {
			parts = append(parts, fmt.Sprintf("%d untranslated messages", stats.Untranslated))
		}
	}
	if stats.Same > 0 {
		if stats.Same == 1 {
			parts = append(parts, "1 same message")
		} else {
			parts = append(parts, fmt.Sprintf("%d same messages", stats.Same))
		}
	}
	if stats.Obsolete > 0 {
		if stats.Obsolete == 1 {
			parts = append(parts, "1 obsolete entry")
		} else {
			parts = append(parts, fmt.Sprintf("%d obsolete entries", stats.Obsolete))
		}
	}
	if len(parts) == 0 {
		return "0 translated messages.\n"
	}
	return strings.Join(parts, ", ") + ".\n"
}
