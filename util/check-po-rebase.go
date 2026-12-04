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
var rebaseLineRE = regexp.MustCompile(`(?m)^[ \t]*(?:(<[a-zA-Z0-9_-]+>)[ \t]*)?([\pL\pN_-]*)[ \t]*[,，][ \t]*([\pL\pM\pN_-]*)(?:[ \t]+|$)`)

func rebaseExamples(text string, sourceLines map[string]string) ([]typoExample, [][2]typoSpan) {
	var examples []typoExample
	var spans [][2]typoSpan
	for _, m := range rebaseLineRE.FindAllStringSubmatchIndex(text, -1) {
		alias, action := text[m[4]:m[5]], text[m[6]:m[7]]
		if m[2] >= 0 {
			// A translated synopsis can move a metavar in front of its
			// alias. Recover the row only if that operand belongs to
			// the original instruction with this exact alias.
			if alias == "" || !strings.Contains(sourceLines[alias], text[m[2]:m[3]]) {
				continue
			}
		}
		if action == "" {
			tail := strings.TrimLeft(text[m[7]:], " \t")
			if tail != "" && !strings.HasPrefix(tail, "\n") && !strings.HasPrefix(tail, "=") && !strings.HasPrefix(tail, "<") {
				continue
			}
		}
		if sourceLines == nil {
			line := text[m[7]:]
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
		spans = append(spans, [2]typoSpan{{m[4], m[5]}, {m[6], m[7]}})
	}
	return examples, spans
}

func rebaseFields(form typoForm) []typoField {
	source, left := rebaseExamples(form.source, nil)
	if len(source) == 0 {
		return nil
	}
	sourceLines := make(map[string]string)
	for i, spans := range left {
		line := form.source[spans[1].end:]
		if end := strings.IndexAny(line, "\n="); end >= 0 {
			line = line[:end]
		}
		sourceLines[source[i].tokens[0]] = line
	}
	target, right := rebaseExamples(form.target, sourceLines)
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
