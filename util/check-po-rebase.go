//go:build typo_rebase
// +build typo_rebase

package util

import (
	"regexp"
	"strings"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, rebaseFields)
}

var rebaseActions = map[string]string{
	"p": "pick", "r": "reword", "e": "edit", "s": "squash", "f": "fixup",
	"x": "exec", "b": "break", "d": "drop", "l": "label", "t": "reset",
	"m": "merge", "u": "update-ref",
}

// The template lists each instruction on its own line as "p, pick".
// Localized operands and everything following the action are outside
// these two fields (including prose on wrapped continuation lines).
var rebaseLineRE = regexp.MustCompile(`(?m)^[ \t]*([\pL\pN_-]*)[ \t]*[,，][ \t]*([\pL\pM\pN_-]*)(?:[ \t]+|$)`)

func rebaseExamples(text string, source bool) ([]typoExample, [][2]typoSpan) {
	var examples []typoExample
	var spans [][2]typoSpan
	for _, m := range rebaseLineRE.FindAllStringSubmatchIndex(text, -1) {
		alias, action := text[m[2]:m[3]], text[m[4]:m[5]]
		if action == "" {
			tail := strings.TrimLeft(text[m[5]:], " \t")
			if tail != "" && !strings.HasPrefix(tail, "\n") && !strings.HasPrefix(tail, "=") && !strings.HasPrefix(tail, "<") {
				continue
			}
		}
		if source {
			line := text[m[5]:]
			if end := strings.IndexByte(line, '\n'); end >= 0 {
				line = line[:end]
			}
			if rebaseActions[alias] != action || action == "" ||
				!(strings.Contains(line, " = ") || action == "merge" && strings.HasPrefix(line, " [")) {
				continue
			}
		}
		examples = append(examples, typoExample{kind: "rebase instruction",
			tokens: []string{alias, action}, anchors: []string{"alias " + alias, "action " + action}})
		spans = append(spans, [2]typoSpan{{m[2], m[3]}, {m[4], m[5]}})
	}
	return examples, spans
}

func rebaseFields(form typoForm) []typoField {
	source, left := rebaseExamples(form.source, true)
	if len(source) == 0 {
		return nil
	}
	target, right := rebaseExamples(form.target, false)
	var fields []typoField
	for i, pair := range pairTypoExamples(source, target) {
		if pair.target < 0 {
			continue
		}
		for j, rule := range []string{"rebase-alias", "rebase-action"} {
			field := typoField{rule: rule, source: &left[i][j], target: &right[pair.target][j]}
			if field.target.start == field.target.end {
				field.target, field.missing = nil, true
			}
			fields = append(fields, field)
		}
	}
	return fields
}
