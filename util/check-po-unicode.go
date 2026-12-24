package util

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

// Only fields with context-sensitive marks survive the history pass.
type unicodeField struct {
	key   FormatFindingKey
	value string
	marks []unicodeMark
}

func (m unicodeMark) add(out *FormatFindings, key FormatFindingKey, value string) {
	if m.excepted(key) {
		return
	}
	key.FirstLine, key.LastLine = m.first, m.last
	key.Phase, key.Rule, key.Occurrence = "policy", m.rule, m.position
	key.Reason = m.reason
	// Several NULs can share one decoded character position.
	key.Actual = fmt.Sprintf("U+%04X@%d", m.code, m.absolute)
	level := log.ErrorLevel
	if !m.review && m.warning {
		level = log.WarnLevel
	}
	info := &unicodeDiagnostic{code: m.code, end: m.end, absolute: m.absolute, review: m.review,
		fix: m.fix, evidence: m.evidence, excerpt: m.excerpt(value)}
	out.Add(FormatFinding{FormatFindingKey: key, Level: level, Sources: []string{"Git"}, unicodeInfo: info})
}

func reportUnicode(out FormatFindings) CheckResult {
	if len(out.items) == 0 {
		return CheckPassed
	}
	currentPOFile().countFindings("unicode", out)
	poAssessment{findings: out}.reportFindings("", "PO Unicode controls")
	for _, f := range out.items {
		if f.Level <= log.ErrorLevel {
			return CheckFailed
		}
	}
	return CheckPassed
}

// Check the raw spelling for possible NUL even when gettext returned
// an empty field. A numeric escape may itself span physical lines.
func possibleNUL(line rawPoLine) bool {
	raw := strings.ReplaceAll(line.Raw, "\\\n", "")
	return strings.Contains(raw, "\x00") || strings.Contains(raw, "\\0") ||
		strings.Contains(raw, "\\400") || strings.Contains(raw, "\\x")
}

func collectControls(key catalogRevision, data []byte, entries []decodedPoEntry, final bool, out *FormatFindings) []unicodeField {
	var pending []unicodeField
	file := FormatFindingKey{Path: key.path, Revision: key.revision, SourceField: "file"}
	if bytes.HasPrefix(data, []byte("\ufeff")) {
		unicodeMark{code: '\ufeff', first: 1, last: 1, rule: controlRule, reason: "initial BOM", warning: true}.add(out, file, "")
	}
	var starts []int
	offsets := func() []int {
		if starts == nil {
			starts = physicalLineOffsets(data)
		}
		return starts
	}
	seen := make(map[int]bool)
	locale := strings.TrimSuffix(filepath.Base(key.path), ".po")
	for _, entry := range entries {
		var declaration FormatFindingKey
		entry.eachTranslation(func(field decodedPoField, group []rawPoLine) {
			marks := scanControls(field.Value)
			if len(marks) == 0 && !slices.ContainsFunc(group, possibleNUL) {
				return
			}
			if declaration.Path == "" {
				declaration = declarationKey(locale, entry)
			}
			k := declaration
			if field.Kind == poLineMsgstrN {
				k.HasForm = true
				var err error
				if k.Form, err = strconv.Atoi(pluralDecimal(field.Index)); err != nil {
					k.Form = -1
				}
			}
			k.SourceField = field.translationName()
			if entry.Header != nil {
				k.SourceField = "Header msgstr"
			}
			for i := range marks {
				marks[i].first, marks[i].last, marks[i].absolute = field.FirstLine, field.LastLine, -1
			}
			lines := offsets()
			display := redactUnicodeURLs(field.Value)
			index, chars := 0, 0
			traceTranslation(group, func(n int, first, last poPosition, c byte) {
				if c == 0 {
					pos := lines[first.line-1] + first.column
					seen[pos] = true
					unicodeMark{offset: n, position: chars + 1, absolute: pos, first: first.line, last: last.line, rule: controlRule, reason: "embedded NUL"}.add(out, k, display)
					return
				}
				if utf8.RuneStart(c) {
					chars++
				}
				if index < len(marks) {
					m := &marks[index]
					if n == m.offset {
						m.first, m.absolute = first.line, lines[first.line-1]+first.column
					}
					if n+1 == m.offset+utf8.RuneLen(m.code) {
						m.last = last.line
						index++
					}
				}
			})
			var candidates []unicodeMark
			for _, m := range marks {
				switch m.rule {
				case controlRule, bidiRule:
					m.add(out, k, display)
				case invisibleRule:
					if final {
						candidates = append(candidates, m)
					}
				}
			}
			if len(candidates) > 0 {
				pending = append(pending, unicodeField{k, field.Value, candidates})
			}
		})
	}
	// A raw NUL may prevent even the field declaration from parsing.
	for i, c := range data {
		if c == 0 && !seen[i] {
			lines := offsets()
			line := sort.Search(len(lines), func(j int) bool { return lines[j] > i })
			unicodeMark{first: line, last: line, absolute: i, rule: controlRule, reason: "embedded NUL"}.add(out, file, "")
		}
	}
	return pending
}

func (s *checkSession) checkUnicode(key catalogRevision, data []byte, entries []decodedPoEntry) CheckResult {
	if s.policy == genericProject {
		return CheckPassed
	}
	var out FormatFindings
	fields := collectControls(key, data, entries, key.revision == s.unicodeHead, &out)
	if len(fields) > 0 {
		// Local comparisons load their template later. Reuse that catalog
		// and any merge-base evidence instead of fetching another copy.
		if s.policy == localGitProject || key.revision != "" && s.regressionsEnabled() {
			if s.unicodePending == nil {
				s.unicodePending = make(map[catalogRevision][]unicodeField)
			}
			s.unicodePending[key] = fields
		} else {
			var snap *templateSnapshot
			if key.revision == "" && s.snapshot != nil {
				snap, _ = s.snapshot()
			}
			reviewUnicode(fields, snap, nil, nil, &out)
		}
	}
	return reportUnicode(out)
}

func (s *checkSession) finishUnicode(key catalogRevision, snap *templateSnapshot, base, head *translationCatalog) CheckResult {
	fields := s.unicodePending[key]
	if len(fields) == 0 {
		return CheckPassed
	}
	delete(s.unicodePending, key)
	var out FormatFindings
	reviewUnicode(fields, snap, base, head, &out)
	return reportUnicode(out)
}

// Failed parsing, missing snapshots and excluded paths must not silently
// drop a review that was waiting for its baseline.
func (s *checkSession) drainUnicode() CheckResult {
	var paths []string
	for key := range s.unicodePending {
		paths = append(paths, key.path)
	}
	sort.Strings(paths)
	result := CheckPassed
	for _, path := range paths {
		result = result.Merge(s.finishUnicode(catalogRevision{s.unicodeHead, path}, nil, nil, nil))
	}
	return result
}
