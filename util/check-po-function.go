//go:build typo_function
// +build typo_function

package util

import (
	"regexp"
	"strings"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, functionFields)
}

var functionWordRE = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*\b`)

type functionCall struct {
	name, parens typoSpan
}

// Only the source's empty-call notation establishes a constraint. A bare
// target name can witness lost parentheses if it names a source call.
func functionExamples(text string, sourceNames map[string]bool) ([]typoExample, []functionCall) {
	var examples []typoExample
	var calls []functionCall
	for _, pos := range functionWordRE.FindAllStringIndex(text, -1) {
		start, end := pos[0], pos[1]
		if start > 0 && strings.ContainsRune("%$/.", rune(text[start-1])) {
			continue
		}
		name := text[start:end]
		parens := ""
		open := end
		if sourceNames[name] {
			for open < len(text) && (text[open] == ' ' || text[open] == '\t') {
				open++
			}
		}
		if strings.HasPrefix(text[open:], "()") {
			parens = "()"
		} else if !sourceNames[name] {
			continue
		} else if text[open:] == "(" {
			parens = "("
		} else if open < len(text) && text[open] == '(' {
			// The original name survives, but this could be a call with
			// arguments. Avoid attributing a missing pair to this token.
			continue
		}
		examples = append(examples, typoExample{kind: "function", tokens: []string{name, parens},
			anchors: []string{name, parens}})
		calls = append(calls, functionCall{typoSpan{start, end}, typoSpan{open, open + len(parens)}})
	}
	return examples, calls
}

// A bare name can be an idiomatic reference to the function in prose.
// Require a literal code span, standalone call, or a diagnostic in which
// the call itself reports a result before claiming missing parentheses.
func literalFunctionCall(text string, call functionCall) bool {
	before, after := text[:call.name.start], text[call.parens.end:]
	if strings.HasSuffix(before, "`") && strings.HasPrefix(after, "`") {
		return true
	}
	if strings.TrimSpace(before) != "" {
		return false
	}
	words := strings.Fields(after)
	return len(words) == 0 || words[0] == "returned" || words[0] == "failed"
}

func functionFields(form typoForm) []typoField {
	src, calls := functionExamples(form.source, nil)
	if len(src) == 0 {
		return nil
	}
	names := make(map[string]bool)
	for _, ex := range src {
		names[ex.tokens[0]] = true
	}
	dst, translated := functionExamples(form.target, names)
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		if pair.target < 0 {
			continue
		}
		s, d := &calls[i], &translated[pair.target]
		if d.parens.start == d.parens.end && !literalFunctionCall(form.source, *s) {
			continue
		}
		fields = append(fields, typoField{rule: "function-name", source: &s.name, target: &d.name})
		field := typoField{rule: "function-parens", source: &s.parens}
		if d.parens.start == d.parens.end {
			field.missing = true
		} else {
			field.target = &d.parens
		}
		fields = append(fields, field)
	}
	return fields
}
