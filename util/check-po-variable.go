//go:build typo_variable
// +build typo_variable

package util

import (
	"regexp"
	"strings"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, variableFields)
}

// A positional printf argument contains a dollar sign too. Consume it
// before looking for expansions, including positional widths and precisions.
var variableTokenRE = regexp.MustCompile(`[%*][0-9]+\$|\$\$|\$\{[^{}\n]*\}|\$\{[A-Za-z_][A-Za-z_0-9]*$|\$[A-Za-z_][A-Za-z_0-9]*|\bGIT_[A-Z_0-9]+\b`)
var variableNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

// Recognize bare environment names documented in the translation template.
// Other uppercase identifiers do not establish an environment constraint.
func templateEnvironmentName(name string) bool {
	switch name {
	case "GIT_ATTR_SOURCE", "GIT_AUTHOR_DATE", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_NAME",
		"GIT_DIR", "GIT_DISCOVERY_ACROSS_FILESYSTEM", "GIT_INDEX_VERSION":
		return true
	}
	return false
}

func variableExamples(text string, source bool) ([]typoExample, []typoSpan) {
	var examples []typoExample
	var spans []typoSpan
	for _, pos := range variableTokenRE.FindAllStringIndex(text, -1) {
		raw := text[pos[0]:pos[1]]
		kind, name := "shell-variable", raw
		unclosed := false
		switch {
		case raw[0] == '%' || raw[0] == '*' || raw == "$$":
			continue
		case raw[0] == '$':
			start := pos[0]
			for start > 0 && text[start-1] == '\\' {
				start--
			}
			if (pos[0]-start)%2 != 0 {
				continue
			}
			name = raw[1:]
			if name[0] == '{' {
				unclosed = !strings.HasSuffix(name, "}")
				if source && unclosed {
					continue
				}
				name = strings.TrimSuffix(name[1:], "}")
				if !variableNameRE.MatchString(name) {
					continue
				}
			}
		default:
			// A bracketed directory component, as in <GIT_DIR>/info/grafts,
			// names a metavar even when it resembles an environment name.
			if pos[0] > 0 && text[pos[0]-1] == '<' && strings.HasPrefix(text[pos[1]:], ">/") {
				continue
			}
			if source && !templateEnvironmentName(name) {
				continue
			}
			kind = "environment-name"
		}
		example := typoExample{kind: kind, tokens: []string{name}, anchors: []string{kind, name}}
		if unclosed {
			// A partial expansion must keep its name to establish a pair.
			example.tokens = append(example.tokens, "{")
			example.anchors = []string{name}
		}
		examples = append(examples, example)
		spans = append(spans, typoSpan{pos[0], pos[1]})
	}
	return examples, spans
}

func variableFields(form typoForm) []typoField {
	if !strings.Contains(form.source, "$") && !strings.Contains(form.source, "GIT_") {
		return nil
	}
	src, srcSpans := variableExamples(form.source, true)
	if len(src) == 0 {
		return nil
	}
	dst, dstSpans := variableExamples(form.target, false)
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		if j := pair.target; j >= 0 {
			if len(dst[j].tokens) == 2 && form.source[srcSpans[i].end-1] == '}' {
				brace := typoSpan{srcSpans[i].end - 1, srcSpans[i].end}
				fields = append(fields, typoField{rule: src[i].kind, source: &brace, missing: true})
				continue
			}
			fields = append(fields, typoField{rule: src[i].kind, source: &srcSpans[i], target: &dstSpans[j],
				equivalent: equalExample(src[i], dst[j])})
		}
	}
	return fields
}
