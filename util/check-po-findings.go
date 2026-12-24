package util

import (
	"cmp"
	"slices"

	log "github.com/sirupsen/logrus"
)

// FormatFindingKey identifies one confirmed problem. Use an immutable Git
// revision or a per-input snapshot ID, and the original path and entry
// range, never a temporary filename or the line printed by msgfmt.
// Phase describes the check itself. History and final execution belong
// in Sources. Expected and Actual are canonical values, not display text.
type FormatFindingKey struct {
	Path, Revision, Snapshot, Locale string
	FirstLine, LastLine              int
	HasContext                       bool
	Context, MsgID, MsgIDPlural      string
	EntryInstance                    int
	HasForm                          bool
	Form                             int
	Phase, Rule, Family, Reason      string
	SourceField                      string // msgid or msgid_plural for argument checks
	Argument                         int    // one-based, zero when absent
	Variable                         string
	Occurrence                       int // distinguishes repeated uses of one argument
	Expected, Actual                 string
}

// FormatFinding carries display evidence independently of check results.
// Each native detail keeps the full text of one associated diagnostic.
type FormatFinding struct {
	FormatFindingKey
	unicodeInfo                          *unicodeDiagnostic
	Level                                log.Level
	Sources, TargetGroups, NativeDetails []string
}

// FormatFindings belongs to one check. Only add confirmed matches here;
// ambiguous native output and execution failures remain independent.
type FormatFindings struct {
	coverage *FormatCoverage
	index    map[FormatFindingKey]int
	items    []FormatFinding
}

func appendDistinct(dst, values []string) []string {
	for _, value := range values {
		if !slices.Contains(dst, value) {
			dst = append(dst, value)
		}
	}
	return dst
}

// Add combines evidence in encounter order, retaining the highest severity.
func (s *FormatFindings) Add(f FormatFinding) {
	if s.index == nil {
		s.index = make(map[FormatFindingKey]int)
	}
	i, ok := s.index[f.FormatFindingKey]
	if !ok {
		i = len(s.items)
		s.index[f.FormatFindingKey] = i
		s.items = append(s.items, FormatFinding{FormatFindingKey: f.FormatFindingKey, Level: f.Level, unicodeInfo: f.unicodeInfo})
	}
	item := &s.items[i]
	item.Level = min(item.Level, f.Level) // logrus numbers errors below warnings
	item.Sources = appendDistinct(item.Sources, f.Sources)
	item.TargetGroups = appendDistinct(item.TargetGroups, f.TargetGroups)
	item.NativeDetails = appendDistinct(item.NativeDetails, f.NativeDetails)
}

// Ordered returns findings in display order, preserving discovery order
// for ties. Treat the nested evidence slices as read-only.
func (s *FormatFindings) Ordered() []FormatFinding {
	out := slices.Clone(s.items)
	slices.SortStableFunc(out, func(a, b FormatFinding) int {
		return cmp.Or(
			cmp.Compare(a.Path, b.Path),
			cmp.Compare(a.FirstLine, b.FirstLine),
			cmp.Compare(a.Rule, b.Rule),
			cmp.Compare(a.Form, b.Form),
			cmp.Compare(a.Argument, b.Argument),
			cmp.Compare(a.Variable, b.Variable),
			cmp.Compare(a.Occurrence, b.Occurrence),
		)
	})
	return out
}
