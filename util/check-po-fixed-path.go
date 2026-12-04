//go:build typo_fixed_path
// +build typo_fixed_path

package util

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/dict"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, fixedPathFields)
}

// Start at the dotfile so a leading directory, including a translated
// metavar, never becomes part of a field claimed by this rule.
const pathComponent = `[\pL\pM\pN_-]+(?:\.[\pL\pM\pN_-]+)*`

var fixedPathRE = regexp.MustCompile(`\.` + pathComponent + `(?:/` + pathComponent + `)*/?`)

func fixedPathExamples(text string, source bool, locale string) ([]typoExample, [][]typoSpan) {
	var examples []typoExample
	var spans [][]typoSpan
	for _, m := range fixedPathRE.FindAllStringIndex(text, -1) {
		if m[0] > 0 {
			prev, _ := utf8.DecodeLastRuneInString(text[:m[0]])
			if prev != '/' && !inlineBoundary(prev) {
				continue
			}
		}
		path := text[m[0]:m[1]]
		// A particle after an intact filename belongs to the surrounding
		// sentence. Quoted and extended filenames retain their full span.
		rest := text[m[1]:]
		next, _ := utf8.DecodeRuneInString(rest)
		if !source && (rest == "" || unicode.IsSpace(next)) {
			const filename = ".gitattributes"
			if strings.HasPrefix(path, filename) && dict.LiteralSuffixes[locale][path[len(filename):]] {
				path = filename
			}
		}
		if source && path != ".gitattributes" && path != ".git/objects/info/alternates" && path != ".git/" {
			continue
		}
		end := text[m[1]:]
		if strings.HasPrefix(end, ".") {
			end = end[1:]
		}
		if end != "" {
			next, _ := utf8.DecodeRuneInString(end)
			if !inlineBoundary(next) && !strings.ContainsRune(":!?", next) {
				continue
			}
		}
		parts := strings.Split(strings.TrimSuffix(path, "/"), "/")
		kind := "Git dotfile"
		var anchors []string
		if strings.Contains(path, "/") {
			kind = "Git directory"
			anchors = parts
			if len(parts) == 1 && strings.HasSuffix(path, "/") {
				anchors = []string{parts[0], "dot directory/"}
			}
		} else if strings.HasPrefix(parts[0], ".git") {
			anchors = []string{".git filename"}
		}
		var fields []typoSpan
		offset := m[0]
		for _, part := range parts {
			fields = append(fields, typoSpan{offset, offset + len(part)})
			offset += len(part) + 1
		}
		examples = append(examples, typoExample{kind: kind, tokens: parts, anchors: anchors})
		spans = append(spans, fields)
	}
	return examples, spans
}

func fixedPathFields(form typoForm) []typoField {
	left, src := fixedPathExamples(form.source, true, "")
	if len(left) == 0 {
		return nil
	}
	right, dst := fixedPathExamples(form.target, false, form.locale)
	var fields []typoField
	for i, p := range pairTypoExamples(left, right) {
		if p.target < 0 {
			// The complete, distinctive filename must survive. Avoid
			// guessing a range when the target uses unsupported syntax.
			if !p.ambiguous && left[i].kind == "Git dotfile" && !strings.Contains(form.target, left[i].tokens[0]) {
				fields = append(fields, typoField{rule: "fixed path", source: &src[i][0], missing: true})
			}
			continue
		}
		target := dst[p.target]
		if len(src[i]) != len(target) {
			// A matching prefix proves which terminal fields were lost.
			// Different path depths otherwise have ambiguous alignment.
			if len(target) >= len(src[i]) {
				continue
			}
			ok := true
			for j, name := range right[p.target].tokens {
				if name != left[i].tokens[j] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		for j := range src[i] {
			f := typoField{rule: "fixed path", source: &src[i][j]}
			if j < len(target) {
				f.target = &target[j]
			} else {
				f.missing = true
			}
			fields = append(fields, f)
		}
	}
	return fields
}
