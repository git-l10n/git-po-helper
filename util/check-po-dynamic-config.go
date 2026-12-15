package util

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A config template has a section, a formatted subsection, and a
// variable. On the target side also recognize a literal replacing the
// slot, but pair it only when both fixed components survive.
var dynamicConfigRE = regexp.MustCompile(`([\pL][\pL\pM\pN-]*)\.(%(?:[1-9][0-9]*\$)?s|[\pL\pN_-]*)\.([\pL][\pL\pM\pN-]*)`)

// For an implicit %s, count earlier simple conversions. More complex
// directives can consume extra arguments, so leave that binding unknown.
func configFormatArgument(text string, offset int, slot string) string {
	if slot != "%s" {
		return slot
	}
	arg := 1
	for prefix := text[:offset]; ; {
		i := strings.IndexByte(prefix, '%')
		if i < 0 {
			return "%" + strconv.Itoa(arg) + "$s"
		}
		if i+1 >= len(prefix) {
			return ""
		}
		switch prefix[i+1] {
		case '%':
		case 's', 'd', 'i', 'o', 'u', 'x', 'X', 'c', 'p', 'f', 'e', 'g', 'a', 'F', 'E', 'G', 'A':
			arg++
		default:
			return ""
		}
		prefix = prefix[i+2:]
	}
}

func dynamicConfigExamples(text string, source, cFormat bool) ([]typoExample, [][3]typoSpan) {
	var examples []typoExample
	var ranges [][3]typoSpan
	for _, m := range dynamicConfigRE.FindAllStringSubmatchIndex(text, -1) {
		section, slot, variable := text[m[2]:m[3]], text[m[4]:m[5]], text[m[6]:m[7]]
		formatted := strings.HasPrefix(slot, "%")
		if source && !formatted {
			continue
		}
		if m[0] > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:m[0]])
			if !inlineBoundary(r) {
				continue
			}
		}
		if tail := strings.TrimPrefix(text[m[1]:], "."); tail != "" {
			r, _ := utf8.DecodeRuneInString(tail)
			if !inlineBoundary(r) && r != '=' {
				continue
			}
		}
		anchors := []string{section + "." + variable}
		if formatted {
			if cFormat {
				slot = configFormatArgument(text, m[4], slot)
			}
			anchors = append(anchors, section+".%s", "%s."+variable)
		}
		examples = append(examples, typoExample{kind: "dynamic config", tokens: []string{section, slot, variable}, anchors: anchors})
		ranges = append(ranges, [3]typoSpan{{m[2], m[3]}, {m[4], m[5]}, {m[6], m[7]}})
	}
	return examples, ranges
}

func (form typoForm) hasCFormatFlag() bool {
	return form.entry != nil && form.entry.hasCFormatFlag()
}

func (e *GettextEntry) hasCFormatFlag() bool {
	for _, comment := range e.Comments {
		if strings.HasPrefix(comment, "#,") || strings.HasPrefix(comment, "#=") {
			for _, flag := range strings.Split(comment[2:], ",") {
				if strings.TrimSpace(flag) == "c-format" {
					return true
				}
			}
		}
	}
	return false
}

func dynamicConfigFields(form typoForm) []typoField {
	cFormat := form.hasCFormatFlag()
	source, before := dynamicConfigExamples(form.source, true, cFormat)
	if len(source) == 0 {
		return nil
	}
	target, after := dynamicConfigExamples(form.target, false, cFormat)
	var fields []typoField
	for i, pair := range pairTypoExamples(source, target) {
		if pair.target < 0 {
			continue
		}
		for j, role := range []string{"section", "subsection", "variable"} {
			field := typoField{rule: "dynamic config " + role, source: &before[i][j]}
			if dst := &after[pair.target][j]; dst.start == dst.end {
				field.missing = true
			} else {
				left, right := source[i].tokens[j], target[pair.target].tokens[j]
				if j == 1 && (left == "" || right == "") {
					continue
				}
				field.target = dst
				field.equivalent = left == right
				// The legacy key token starts at the conversion letter in
				// "%s.variable". Its suffix is explained by the variable
				// change when both slots bind the same string argument.
				if j == 2 && left != right && source[i].tokens[1] != "" &&
					source[i].tokens[1] == target[pair.target].tokens[1] &&
					strings.HasPrefix(source[i].tokens[1], "%") {
					field.sourceWord = &typoSpan{before[i][1].end - 1, field.source.end}
					field.targetWord = &typoSpan{after[pair.target][1].end - 1, dst.end}
				}
				if j == 1 && left != right && form.source[field.source.start:field.source.end] == form.target[dst.start:dst.end] {
					field.bindingMismatch = true
					field.rule += " (" + left + " vs " + right + ")"
				}
			}
			fields = append(fields, field)
		}
	}
	return fields
}
