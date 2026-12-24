package util

import (
	"strings"
	"unicode/utf8"
)

const (
	controlRule   = "unicode.control"
	bidiRule      = "unicode.bidi-unbalanced"
	invisibleRule = "unicode.invisible-added"
	maxBidiDepth  = 125
)

type unicodeMark struct {
	code                  rune
	offset, position      int // byte and character offsets in the decoded field
	end, stop             int // closing character position and exclusive byte offset
	first, last, absolute int
	rule, reason          string
	fix, evidence         string
	token                 string // Git literal interrupted by U+200B
	warning, review       bool
}

func isolate(r rune) bool { return r >= '\u2066' && r <= '\u2068' }

// Scan each form separately. UAX #9 BD8-BD11: PDF cannot cross an
// isolate. A matching PDI also terminates embeddings inside the isolate.
func scanControls(value string) []unicodeMark {
	var marks []unicodeMark
	var stack []int
	depthExceeded := false
	isolates := 0
	finish := func() {
		for _, index := range stack {
			marks[index].rule = bidiRule
			marks[index].reason = "unclosed directional control"
		}
		stack = stack[:0]
		isolates = 0
		depthExceeded = false
	}
	position := 0
	for offset, r := range value {
		position++
		if r == '\n' || r == '\u2029' || r == '\u0085' || r == '\r' || r >= 0x1c && r <= 0x1e {
			finish()
		}
		if r == '\t' || r == '\n' || r >= ' ' && r < 0x7f {
			continue
		}
		m := unicodeMark{code: r, offset: offset, position: position, rule: controlRule}
		switch {
		case r < ' ' || r >= 0x7f && r <= 0x9f:
			m.reason = "unexpected control"
		case r == '\ufeff' || r == '\u2028' || r == '\u2029' || r == '\u2007' || r == '\u205f':
			m.warning, m.reason = true, "unexpected spacing or internal BOM"
		case r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069':
			if depthExceeded {
				continue
			}
			switch r {
			case '\u202c', '\u2069':
				pdi := r == '\u2069'
				if len(stack) == 0 || pdi && isolates == 0 || !pdi && isolate(marks[stack[len(stack)-1]].code) {
					m.rule, m.reason = bidiRule, "unmatched directional terminator"
					break
				}
				for {
					open := &marks[stack[len(stack)-1]]
					stack = stack[:len(stack)-1]
					open.end, open.stop = position, offset+utf8.RuneLen(r)
					if !pdi {
						break
					}
					if isolate(open.code) {
						isolates--
						break
					}
					open.rule, open.reason = bidiRule, "missing PDF before PDI"
				}
				continue
			default:
				if len(stack) == maxBidiDepth {
					depthExceeded = true
					// These openers have no verifiable closing position.
					// Report one review for the paragraph instead.
					for _, index := range stack {
						marks[index].rule = ""
					}
					stack = stack[:0]
					m.rule, m.reason, m.review = bidiRule, "directional analysis depth exceeded", true
					break
				}
				stack = append(stack, len(marks))
				if isolate(r) {
					isolates++
				}
				m.rule = invisibleRule
				m.reason = "directional scope"
				if r == '\u202d' || r == '\u202e' {
					m.reason = "directional override"
				}
			}
		case strings.ContainsRune("\u061c\u200b\u200c\u200d\u200e\u200f\u2060", r):
			m.rule, m.reason = invisibleRule, "invisible character"
		default:
			continue
		}
		marks = append(marks, m)
	}
	finish()
	if strings.ContainsRune(value, zeroWidthSpace) {
		locateSplitTokens(value, marks)
	}
	return marks
}
