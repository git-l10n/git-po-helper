package util

import (
	"slices"
	"strconv"
	"strings"
)

// Keep each spelling and its original comment lines for declaration
// diagnostics, even when fuzzy suppresses translation checks.
type poFlagSet struct {
	versions []string // empty only for the generic policy
	lines    map[string][]rawPoLine
}

func (f poFlagSet) fuzzy() bool { return len(f.lines["fuzzy"]) != 0 }

func (f poFlagSet) positive(family string) bool {
	return len(f.lines[family]) != 0 || len(f.lines["possible-"+family]) != 0
}

func (f poFlagSet) conflict(family string) bool {
	return f.positive(family) && len(f.lines["no-"+family]) != 0
}

func (f poFlagSet) checkTranslation(family string) bool {
	return !f.fuzzy() && f.positive(family) && len(f.lines["no-"+family]) == 0
}

func knownPoFlag(flag string) bool {
	if flag == "fuzzy" || strings.HasPrefix(flag, "range:") {
		return true
	}
	family, ok := strings.CutPrefix(flag, "possible-")
	if !ok {
		family = strings.TrimPrefix(flag, "no-")
	}
	return family == "c-format" || family == "perl-format" || family == "sh-format"
}

func (e rawPoEntry) flagLines(equals, equalsFuzzy bool) map[string][]rawPoLine {
	lines := make(map[string][]rawPoLine)
	for _, line := range e.Lines {
		if line.Kind != poLineFlagHashComma && line.Kind != poLineFlagHashEq {
			continue
		}
		raw := strings.TrimSpace(strings.ReplaceAll(line.Raw, "\\\n", ""))
		if !strings.HasPrefix(raw, "#,") && !strings.HasPrefix(raw, "#=") {
			continue
		}
		for token := range strings.SplitSeq(raw[2:], ",") {
			flag := strings.TrimSpace(token)
			if !knownPoFlag(flag) {
				continue
			}
			if line.Kind == poLineFlagHashEq {
				if flag == "fuzzy" && !equalsFuzzy || flag != "fuzzy" && !equals {
					continue
				}
			}
			at := lines[flag]
			if len(at) == 0 || at[len(at)-1].FirstLine != line.FirstLine {
				lines[flag] = append(at, line)
			}
		}
	}
	return lines
}

func (e rawPoEntry) effectiveFlags(c *FormatCoverage) []poFlagSet {
	if c == nil || e.Obsolete {
		return nil
	}
	if c.GenericOnly() {
		return []poFlagSet{{lines: e.flagLines(true, true)}}
	}
	var sets []poFlagSet
	for _, group := range c.groups {
		var equals, equalsFuzzy, formatKnown, fuzzyKnown bool
		for _, item := range group.Evidence {
			switch {
			case item.Rule == "c-format" && item.Fixture == "legacy":
				formatKnown = true
				equals = item.Rejected // #= c-format exposes the mismatch
			case item.Rule == "fuzzy" && item.Fixture == "mixed":
				fuzzyKnown = true
				equalsFuzzy = !item.Rejected // #= fuzzy hides the mismatch
			}
		}
		if !formatKnown || !fuzzyKnown {
			continue
		}
		lines := e.flagLines(equals, equalsFuzzy)
		// Equal spellings need only one check. Retain duplicate locations
		// from both comment syntaxes for the combined result.
		i := slices.IndexFunc(sets, func(set poFlagSet) bool {
			if len(set.lines) != len(lines) {
				return false
			}
			for name := range lines {
				if set.lines[name] == nil {
					return false
				}
			}
			return true
		})
		if i < 0 {
			i = len(sets)
			sets = append(sets, poFlagSet{lines: lines})
		}
		for name, at := range lines {
			if len(at) > len(sets[i].lines[name]) {
				sets[i].lines[name] = at
			}
		}
		sets[i].versions = append(sets[i].versions, group.Versions...)
	}
	return sets
}

type pluralRange struct {
	low, high uint64
	valid     bool
}

// Use only unambiguous range declarations from this version's flags.
// Missing, conflicting or malformed ranges leave the normal checks intact.
func (f poFlagSet) pluralRange() pluralRange {
	var r pluralRange
	for flag := range f.lines {
		if !strings.HasPrefix(flag, "range:") {
			continue
		}
		text, ok := strings.CutPrefix(flag, "range: ")
		if !ok || r.valid {
			return pluralRange{}
		}
		left, right, _ := strings.Cut(strings.TrimLeft(text, " "), "..")
		lo, errLo := strconv.ParseUint(left, 10, 64)
		hi, errHi := strconv.ParseUint(right, 10, 64)
		if errLo != nil || errHi != nil || lo > hi {
			return pluralRange{}
		}
		r = pluralRange{lo, hi, true}
	}
	return r
}
