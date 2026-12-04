package util

import (
	"sort"

	"github.com/git-l10n/git-po-helper/dict"
)

// Report individual grammar fields in raw, unescaped text. A parent rule
// delegates nested syntax by yielding the leaf fields it actually compared.
// For overlapping rules, pass the most specific rule first.
type typoFieldRule func(typoForm) []typoField

type typoField struct {
	rule           string
	source, target *typoSpan
	// A rule may prove an enclosing legacy word differs only in this field.
	sourceWord, targetWord *typoSpan
	// Set only after pairing proves the source field has no counterpart.
	// An unmatched or ambiguously parsed side alone is insufficient.
	missing bool
	// A translated metavar can be equivalent despite different spelling.
	equivalent bool
	// Equal raw directives can refer to different positional arguments.
	bindingMismatch bool
}

func (s *typoSpan) within(text string) bool {
	return s != nil && s.start >= 0 && s.start < s.end && s.end <= len(text)
}

func compareTypoFields(form typoForm, fields []typoField, legacy []typoFinding) []typoFinding {
	if len(fields) == 0 {
		return legacy
	}
	var claims []typoField
	var findings []typoFinding
	type fieldInstance struct{ source, target typoSpan }
	seen := make(map[fieldInstance]bool)
	for _, f := range fields {
		if !f.source.within(form.source) || !(f.target.within(form.target) || f.target == nil && f.missing) {
			continue
		}
		key := fieldInstance{source: *f.source}
		expected := form.source[f.source.start:f.source.end]
		var observed string
		if f.target != nil {
			key.target = *f.target
			observed = form.target[f.target.start:f.target.end]
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		claims = append(claims, f)
		if f.bindingMismatch || expected != observed && !(f.target != nil && f.equivalent) {
			findings = append(findings, typoFinding{rule: f.rule, expected: expected, observed: observed,
				source: f.source, target: f.target})
		}
	}
	if len(claims) == 0 || len(legacy) == 0 {
		return append(findings, legacy...)
	}
	srcTokens := dict.FindKeepWordRanges(form.source)
	dstTokens := dict.FindKeepWordRanges(form.target)
	for _, f := range legacy {
		spans := f.occurrences
		sourceSide := f.expected != ""
		if len(spans) == 0 {
			if sourceSide {
				spans = []*typoSpan{f.source}
			} else {
				spans = []*typoSpan{f.target}
			}
		}
		text, otherText, otherTokens := form.source, form.target, dstTokens
		if !sourceSide {
			text, otherText, otherTokens = form.target, form.source, srcTokens
		}
		allCovered := true
		for _, span := range spans {
			covered, overlap := tokenCoverage(span, sourceSide, claims, text, otherText, otherTokens)
			f.reviewOverlap = f.reviewOverlap || overlap
			allCovered = allCovered && covered
		}
		if !allCovered {
			findings = append(findings, f)
		}
	}
	return findings
}

// A compound legacy word is explained when the paired fields belong to
// one counterpart word and all bytes outside those fields agree.
func tokenCoverage(token *typoSpan, sourceSide bool, claims []typoField, text, otherText string, otherTokens [][]int) (covered, overlap bool) {
	type pair struct{ field, other *typoSpan }
	var parts []pair
	for _, claim := range claims {
		field, other, word := claim.source, claim.target, claim.sourceWord
		if !sourceSide {
			field, other, word = other, field, claim.targetWord
		}
		if field == nil {
			continue
		}
		if token == nil {
			return false, true
		}
		if word.within(text) && *word == *token {
			return true, true
		}
		if token.start < field.end && field.start < token.end {
			parts = append(parts, pair{field, other})
		}
	}
	if len(parts) == 0 {
		return false, false
	}
	if len(parts) == 1 && *parts[0].field == *token {
		return true, true
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].field.start < parts[j].field.start })
	first := parts[0]
	if first.other == nil {
		return false, true
	}
	start := first.other.start - (first.field.start - token.start)
	if start < 0 {
		return false, true
	}
	pos, otherPos := token.start, start
	for _, p := range parts {
		if p.other == nil || p.field.start < pos || p.field.end > token.end || p.other.start < otherPos ||
			text[pos:p.field.start] != otherText[otherPos:p.other.start] {
			return false, true
		}
		pos, otherPos = p.field.end, p.other.end
	}
	end := otherPos + (token.end - pos)
	for _, t := range otherTokens {
		if t[0] == start && t[1] == end {
			return text[pos:token.end] == otherText[otherPos:end], true
		}
	}
	return false, true
}
