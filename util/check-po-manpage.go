package util

import (
	"regexp"
	"strings"
)

var manpageRE = regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9_-]*)[ \t]*\(([1-9])\)`)

type manpageRef struct {
	full, name typoSpan
}

// Require compact notation in the source to avoid numbered lists. A
// translation may add spacing or rename a page to another command.
func manpageExamples(text string, source bool) ([]typoExample, []manpageRef) {
	var examples []typoExample
	var spans []manpageRef
	for _, m := range manpageRE.FindAllStringSubmatchIndex(text, -1) {
		name, section := text[m[2]:m[3]], text[m[4]:m[5]]
		if source && (text[m[3]] != '(' || (name != "git" && name != "grep" && !strings.HasPrefix(name, "git-"))) {
			continue
		}
		examples = append(examples, typoExample{
			kind: "manpage", tokens: []string{name, section}, anchors: []string{name, section},
		})
		spans = append(spans, manpageRef{typoSpan{m[0], m[1]}, typoSpan{m[2], m[3]}})
	}
	return examples, spans
}

func manpageFields(form typoForm) []typoField {
	if !strings.Contains(form.source, "(") || (!strings.Contains(form.source, "git") && !strings.Contains(form.source, "grep")) {
		return nil
	}
	src, from := manpageExamples(form.source, true)
	if len(src) == 0 {
		return nil
	}
	dst, to := manpageExamples(form.target, false)
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		if pair.ambiguous {
			continue
		}
		// The legacy matcher sees just the page name, without the section.
		field := typoField{rule: "literal.manpage", source: &from[i].full, sourceWord: &from[i].name}
		if pair.target < 0 {
			field.missing = true
		} else {
			field.target = &to[pair.target].full
			field.targetWord = &to[pair.target].name
			field.equivalent = equalExample(src[i], dst[pair.target])
		}
		fields = append(fields, field)
	}
	return fields
}
