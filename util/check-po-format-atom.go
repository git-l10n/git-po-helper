//go:build typo_format_atom
// +build typo_format_atom

package util

import (
	"regexp"
	"strings"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, formatAtomFields)
}

var formatAtomRE = regexp.MustCompile(`(%{1,2})\(([\pL][\pL\pM\pN-]*)([:,=][^()\n]*)?\)`)
var atomArgTokenRE = regexp.MustCompile(`[:,=]|<[^<>()\n]+>|%(?:[1-9][0-9]*\$)?s|[\pL\pM\pN_-]+`)

func formatAtoms(text string, source, cFormat bool) ([]typoExample, [][]typoSpan) {
	var examples []typoExample
	var fields [][]typoSpan
	for _, m := range formatAtomRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 && text[m[0]-1] == '%' {
			continue
		}
		name := text[m[4]:m[5]]
		if source {
			// Only a valid source atom establishes a delimiter constraint.
			if m[6] >= 0 && text[m[6]] != ':' {
				continue
			}
			switch name {
			case "ahead-behind", "align", "color", "else", "end", "is-base", "then", "trailers":
			default:
				continue
			}
			if (m[3]-m[2] == 2) != cFormat {
				continue
			}
		}
		spans := []typoSpan{{m[2], m[3]}, {m[4], m[5]}}
		tokens := []string{text[m[2]:m[3]], name}
		// Accept only a completely tokenized argument list. Adjacent
		// separators are retained so a lost argument remains visible.
		pos := m[5]
		for _, tok := range atomArgTokenRE.FindAllStringIndex(text[pos:m[1]-1], -1) {
			start, end := m[5]+tok[0], m[5]+tok[1]
			if start != pos {
				break
			}
			word := text[start:end]
			if strings.HasPrefix(word, "<") {
				word = "<...>"
			} else if cFormat && strings.HasPrefix(word, "%") {
				word = configFormatArgument(text, start, word)
			}
			tokens = append(tokens, word)
			spans = append(spans, typoSpan{start, end})
			pos = end
		}
		if pos != m[1]-1 {
			continue
		}
		examples = append(examples, typoExample{kind: "format atom", tokens: tokens,
			anchors: []string{"name " + name, "arguments " + strings.Join(tokens[2:], " ")}})
		fields = append(fields, spans)
	}
	return examples, fields
}

func formatAtomFields(form typoForm) []typoField {
	cFormat := form.hasCFormatFlag()
	src, left := formatAtoms(form.source, true, cFormat)
	if len(src) == 0 {
		return nil
	}
	dst, right := formatAtoms(form.target, false, cFormat)
	if len(src) == 1 && len(dst) == 1 {
		src[0].anchors = append(src[0].anchors, "sole atom")
		dst[0].anchors = append(dst[0].anchors, "sole atom")
	}
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		j := pair.target
		if j < 0 {
			continue
		}
		for k := 0; k < 2; k++ {
			fields = append(fields, typoField{rule: "format-atom", source: &left[i][k], target: &right[j][k]})
		}
		if len(left[i]) != len(right[j]) {
			// A different number of operands or delimiters precludes
			// attributing a substitution to an individual argument.
			field := typoField{rule: "format-atom-arguments"}
			if len(left[i]) == 2 {
				// The paired bare atom acquired an argument list.
				field.source = &typoSpan{left[i][0].start, left[i][1].end + 1}
				field.target = &typoSpan{right[j][0].start, right[j][len(right[j])-1].end + 1}
			} else {
				field.source = &typoSpan{left[i][2].start, left[i][len(left[i])-1].end}
				if len(right[j]) > 2 {
					field.target = &typoSpan{right[j][2].start, right[j][len(right[j])-1].end}
				} else {
					field.missing = true
				}
			}
			fields = append(fields, field)
			continue
		}
		for k := 2; k < len(left[i]); k++ {
			want, got := src[i].tokens[k], dst[j].tokens[k]
			if want == "" || got == "" {
				continue // Unknown printf argument binding.
			}
			field := typoField{rule: "format-atom-argument", source: &left[i][k], target: &right[j][k]}
			// The source designates a placeholder. A translation can
			// spell it as a bare word, as in Bulgarian instructions.
			field.equivalent = want == got || want == "<...>" && !strings.ContainsAny(got, ":,=%<>")
			field.bindingMismatch = cFormat && strings.HasPrefix(want, "%") && want != got
			fields = append(fields, field)
		}
	}
	return fields
}
