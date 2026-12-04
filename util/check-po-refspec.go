//go:build typo_refspec
// +build typo_refspec

package util

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, refspecFields)
}

const refspecSlot = `(?:<[^<>/\s]+>|%(?:[1-9][0-9]*\$)?s)`
const refspecPath = `refs/(?:[\w-]+/)+(?:` + refspecSlot + `|\*|[\w-]+)`

// A push/fetch command supplies context for a short mapping. Outside a
// command, accept only a mapping to a qualified refs/ destination.
var refspecRE = regexp.MustCompile(`(?:git[ \t]+(push|fetch)[ \t]+([^\s'"\x60]+)[ \t]+)?\+?(HEAD|` +
	refspecSlot + `|` + refspecPath + `)(:|[ \t]*)(` + refspecPath + `|` + refspecSlot + `|[\pL\pM\pN_-]+)`)

// Canonicalize stand-alone string slots for pairing. Keep the original
// text and byte offsets for diagnostics and for unsupported formats.
func refspecOperand(text string, start, end int) string {
	operand := text[start:end]
	if operand == "%s" {
		if arg := configFormatArgument(text, start, operand); arg != "" {
			return arg
		}
	}
	return operand
}

func refspecExamples(text string, source bool) ([]typoExample, []typoSpan) {
	var examples []typoExample
	var separators []typoSpan
	for _, m := range refspecRE.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[0], m[1]
		if r, _ := utf8.DecodeLastRuneInString(text[:start]); start > 0 && !inlineBoundary(r) {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(text[end:]); end < len(text) && !inlineBoundary(r) {
			continue
		}
		left, right := refspecOperand(text, m[6], m[7]), refspecOperand(text, m[10], m[11])
		sep := text[m[8]:m[9]]
		if source && sep != ":" {
			continue
		}
		context := "qualified"
		if m[2] >= 0 {
			remote := refspecOperand(text, m[4], m[5])
			context = text[m[2]:m[3]] + " " + remote
		} else if !strings.HasPrefix(right, "refs/") {
			continue
		}
		// A bare branch such as HEADmaster is a single valid operand.
		// Require a recognizable destination before inferring deletion.
		if sep != ":" && !strings.HasPrefix(right, "refs/") && !strings.HasPrefix(right, "<") && !strings.HasPrefix(right, "%") {
			continue
		}
		examples = append(examples, typoExample{kind: "refspec", tokens: []string{context, left, sep, right},
			anchors: []string{context + " " + left}})
		separators = append(separators, typoSpan{m[8], m[9]})
	}
	return examples, separators
}

func refspecFields(form typoForm) []typoField {
	source, left := refspecExamples(form.source, true)
	if len(source) == 0 {
		return nil
	}
	target, right := refspecExamples(form.target, false)
	var fields []typoField
	for i, pair := range pairTypoExamples(source, target) {
		if pair.target < 0 {
			continue
		}
		f := typoField{rule: "refspec", source: &left[i]}
		separator := &right[pair.target]
		if separator.start == separator.end {
			f.missing = true
		} else {
			f.target = separator
		}
		fields = append(fields, f)
	}
	return fields
}
