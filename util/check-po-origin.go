package util

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/dict"
)

// A run of copied bytes can be sliced at any byte boundary. Generated
// text only has a source when the complete replacement is selected.
type originRun struct {
	length int
	raw    typoSpan
	copied bool
}

type mappedText struct {
	text   string
	runs   []originRun
	parent *mappedText
}

func originalText(s string) mappedText {
	return mappedText{text: s}
}

var unknownOrigin = typoSpan{-1, -1}

func (s mappedText) sliceRuns(start, end int) []originRun {
	var runs []originRun
	at := 0
	for _, r := range s.runs {
		stop := at + r.length
		if at >= end {
			break
		}
		if stop > start {
			lo, hi := 0, r.length
			if at < start {
				lo = start - at
			}
			if stop > end {
				hi = end - at
			}
			if lo < hi {
				if r.copied {
					r.raw = typoSpan{r.raw.start + lo, r.raw.start + hi}
				} else if lo != 0 || hi != r.length {
					r.raw = unknownOrigin
				}
				r.length = hi - lo
				runs = append(runs, r)
			}
		}
		at = stop
	}
	return runs
}

func (s mappedText) origin(start, end int) *typoSpan {
	if start >= end {
		return nil
	}
	if s.parent == nil {
		return &typoSpan{start, end}
	}
	runs := s.sliceRuns(start, end)
	if len(runs) == 0 {
		return nil
	}
	result := runs[0].raw
	if result == unknownOrigin {
		return nil
	}
	for _, r := range runs[1:] {
		if result.end != r.raw.start {
			return nil
		}
		result.end = r.raw.end
	}
	return s.parent.origin(result.start, result.end)
}

type replacementPart struct {
	text string
	// Captures retain their input offsets. Literals have start == -1.
	start, end int
}

// Go replacement templates accept $$, $name, and ${name}. ExpandString
// supplies the actual text, including its handling of unknown groups.
var replacementRef = regexp.MustCompile(`\$([\$]|\{[\pL\p{Nd}_]+\}|[\pL\p{Nd}_]+)`)

func replacementParts(re *regexp.Regexp, template, input string, m []int) []replacementPart {
	if re == nil {
		return []replacementPart{{template, -1, -1}}
	}
	var parts []replacementPart
	at := 0
	for _, ref := range replacementRef.FindAllStringIndex(template, -1) {
		if ref[0] > at {
			parts = append(parts, replacementPart{template[at:ref[0]], -1, -1})
		}
		token := template[ref[0]:ref[1]]
		value := string(re.ExpandString(nil, token, input, m))
		name := strings.Trim(token[1:], "{}")
		group, err := strconv.Atoi(name)
		if err != nil || strconv.Itoa(group) != name {
			group = re.SubexpIndex(name)
		}
		if group >= 0 && group < len(m)/2 && m[2*group] >= 0 && value != "" {
			parts = append(parts, replacementPart{value, m[2*group], m[2*group+1]})
		} else if value != "" {
			parts = append(parts, replacementPart{value, -1, -1})
		}
		at = ref[1]
	}
	if at < len(template) {
		parts = append(parts, replacementPart{template[at:], -1, -1})
	}
	return parts
}

// A generated replacement can stand for a single raw word (including
// an option value or an angle-bracketed placeholder), or one character.
// Treat compound expressions and multi-field substitutions as unlocated.
var singleOriginalField = regexp.MustCompile(`^=?(?:[\pL\pN_][\pL\pM\pN_-]*|<[\pL\pN_][\pL\pM\pN_-]*>)$`)

func (s mappedText) replacementRuns(parts []replacementPart, start, end int) []originRun {
	var runs []originRun
	var generated int
	gap := start
	flush := func(next int) {
		if generated > 0 {
			raw := unknownOrigin
			field := s.text[gap:next]
			if utf8.RuneCountInString(field) == 1 || singleOriginalField.MatchString(field) {
				raw = typoSpan{gap, next}
			}
			runs = append(runs, originRun{generated, raw, false})
			generated = 0
		}
	}
	for _, p := range parts {
		if p.start < 0 {
			generated += len(p.text)
			continue
		}
		if p.start < gap || p.end > end {
			// Reordered or repeated captures do not identify a unique field.
			length := 0
			for _, part := range parts {
				length += len(part.text)
			}
			return []originRun{{length, unknownOrigin, false}}
		}
		flush(p.start)
		runs = append(runs, originRun{p.end - p.start, typoSpan{p.start, p.end}, true})
		gap = p.end
	}
	flush(end)
	return runs
}

func (s mappedText) replace(pattern interface{}, replacement string) mappedText {
	var matches [][]int
	var re *regexp.Regexp
	switch p := pattern.(type) {
	case string:
		if p == "" {
			for at := range s.text {
				matches = append(matches, []int{at, at})
			}
			matches = append(matches, []int{len(s.text), len(s.text)})
			break
		}
		for at := 0; at <= len(s.text); {
			offset := strings.Index(s.text[at:], p)
			if offset < 0 {
				break
			}
			start := at + offset
			at = start + len(p)
			matches = append(matches, []int{start, at})
		}
	case *regexp.Regexp:
		re = p
		matches = re.FindAllStringSubmatchIndex(s.text, -1)
	}
	if len(matches) == 0 {
		return s
	}
	var buf strings.Builder
	var runs []originRun
	at := 0
	for _, m := range matches {
		buf.WriteString(s.text[at:m[0]])
		if at < m[0] {
			runs = append(runs, originRun{m[0] - at, typoSpan{at, m[0]}, true})
		}
		parts := replacementParts(re, replacement, s.text, m)
		for _, p := range parts {
			buf.WriteString(p.text)
		}
		runs = append(runs, s.replacementRuns(parts, m[0], m[1])...)
		at = m[1]
	}
	buf.WriteString(s.text[at:])
	if at < len(s.text) {
		runs = append(runs, originRun{len(s.text) - at, typoSpan{at, len(s.text)}, true})
	}
	return mappedText{text: buf.String(), runs: runs, parent: &s}
}

func normalizeTypoText(form typoForm) (mappedText, mappedText) {
	src, dst := originalText(form.source), originalText(form.target)
	for _, rule := range dict.SmudgeMaps[form.locale] {
		if rule.Reverse {
			src = src.replace(rule.Pattern, rule.Replace)
		} else {
			dst = dst.replace(rule.Pattern, rule.Replace)
		}
	}
	for _, rule := range dict.GlobalSkipPatterns {
		src = src.replace(rule.Pattern, rule.Replace)
		dst = dst.replace(rule.Pattern, rule.Replace)
	}
	return src, dst
}
