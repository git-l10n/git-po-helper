package util

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var inlineConfigRE = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9-]*(?:\.[a-zA-Z][a-zA-Z0-9-]*)+)=([\pL\pM\pN_-]*)`)
var gitDashC = regexp.MustCompile(`(?:^|[\s'"\x60])git[ \t]+-c[ \t]+['"]?$`)

func inlineBoundary(r rune) bool {
	return unicode.IsSpace(r) || unicode.In(r, unicode.Pi, unicode.Pf, unicode.Ps, unicode.Pe) ||
		strings.ContainsRune("'\"`，。；,;", r)
}

func inlineAssignments(text string, source bool) ([]typoExample, []typoSpan) {
	var examples []typoExample
	var values []typoSpan
	for _, m := range inlineConfigRE.FindAllStringSubmatchIndex(text, -1) {
		// A trailing '=' proves the value was omitted. Else an empty
		// match may introduce a quoted value or other unsupported syntax.
		if m[4] == m[5] && (source || strings.TrimSpace(text[m[5]:]) != "") {
			continue
		}
		if m[0] > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:m[0]])
			if !inlineBoundary(r) {
				continue
			}
		}
		// A sentence-final period is allowed if a boundary follows.
		tail := strings.TrimPrefix(text[m[1]:], ".")
		if tail != "" {
			r, _ := utf8.DecodeRuneInString(tail)
			if !inlineBoundary(r) {
				continue
			}
		}
		key, value := text[m[2]:m[3]], text[m[4]:m[5]]
		if source {
			switch key {
			case "checkout.defaultRemote", "push.recurseSubmodules", "core.preferSymlinkRefs":
				// These bare assignments occur in Git's translatable prose.
			default:
				if !gitDashC.MatchString(text[:m[0]]) {
					continue
				}
			}
			if value == strings.ToUpper(value) && value != strings.ToLower(value) {
				continue // unbracketed metavar
			}
		}
		examples = append(examples, typoExample{kind: "config-assignment",
			tokens: []string{key, value}, anchors: []string{key}})
		values = append(values, typoSpan{m[4], m[5]})
	}
	return examples, values
}

func inlineConfigFields(form typoForm) []typoField {
	src, before := inlineAssignments(form.source, true)
	if len(src) == 0 {
		return nil
	}
	dst, after := inlineAssignments(form.target, false)
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		if pair.target < 0 {
			continue
		}
		key := src[i].tokens[0]
		field := typoField{rule: key + " value", source: &before[i]}
		value := &after[pair.target]
		if value.start == value.end {
			field.missing = true
		} else {
			field.target = value
		}
		fields = append(fields, field)
	}
	return fields
}
