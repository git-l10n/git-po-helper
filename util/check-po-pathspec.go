//go:build typo_pathspec
// +build typo_pathspec

package util

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, pathspecFields)
}

// The template illustrates the root selector in restore commands. Pair
// each operand with its command and options, including repeated examples.
var restoreSelectorRE = regexp.MustCompile(`\bgit[ \t]+restore\b((?:[ \t]+--[A-Za-z0-9=-]+)*)(?:[ \t]+([:/.\pL\pM\pN_-]+))?`)
var magicKeywordRE = regexp.MustCompile(`\bpathspec magic '([a-z]+)'`)

// An ASCII keyword may directly adjoin translated text in unspaced scripts.
var preservedPrefixRE = regexp.MustCompile(`(^|[^A-Za-z0-9_-])prefix([^A-Za-z0-9_-]|$)`)
var quotedMagicWordRE = regexp.MustCompile(`(['"\x60「『«»“„”‘‚’])[\p{Zs}]*([\pL\pM\pN_-]+)[\p{Zs}]*(['"\x60」』«»“”‘’])`)

func restoreSelectors(text string, source bool) ([]typoExample, []typoSpan) {
	var examples []typoExample
	var spans []typoSpan
	for _, m := range restoreSelectorRE.FindAllStringSubmatchIndex(text, -1) {
		prev, _ := utf8.DecodeLastRuneInString(text[:m[0]])
		if m[0] > 0 && !inlineBoundary(prev) {
			continue
		}
		var value string
		if m[4] >= 0 {
			value = text[m[4]:m[5]]
			if !commandWordEnd(text[m[5]:]) || source && value != ":/" ||
				value != ":/" && !commandEnds(text[:m[0]], text[m[5]:]) {
				continue
			}
		} else if source || !commandEnds(text[:m[0]], text[m[1]:]) {
			continue
		}
		options := "restore " + strings.Join(strings.Fields(text[m[2]:m[3]]), " ")
		examples = append(examples, typoExample{kind: "pathspec", tokens: []string{options, value}, anchors: []string{options}})
		spans = append(spans, typoSpan{m[4], m[5]})
	}
	return examples, spans
}

func pathspecFields(form typoForm) []typoField {
	source, left := restoreSelectors(form.source, true)
	var fields []typoField
	if len(source) > 0 {
		target, right := restoreSelectors(form.target, false)
		for i, pair := range pairTypoExamples(source, target) {
			if pair.target < 0 {
				continue
			}
			f := typoField{rule: "pathspec", source: &left[i]}
			if right[pair.target].start < 0 {
				f.missing = true
			} else {
				f.target = &right[pair.target]
			}
			fields = append(fields, f)
		}
	}

	// A single named magic keyword can be located even when the
	// surrounding explanation and the quotation style both change.
	m := magicKeywordRE.FindStringSubmatchIndex(form.source)
	if m == nil || form.source[m[2]:m[3]] != "prefix" || len(quotedMagicWordRE.FindAllStringIndex(form.source, 2)) != 1 {
		return fields
	}
	words := quotedMagicWordRE.FindAllStringSubmatchIndex(form.target, 2)
	if len(words) == 0 && form.target != "" &&
		!strings.ContainsAny(form.target, "'\"`「」『』«»“„”‘‚’") &&
		!preservedPrefixRE.MatchString(form.target) {
		// The source names a single literal. Its absence is certain even
		// when there is no quoted target field to use as a replacement.
		return append(fields, typoField{rule: "pathspec", source: &typoSpan{m[2], m[3]}, missing: true})
	}
	if len(words) == 1 {
		w := words[0]
		// Translators may quote a different word while retaining the
		// literal elsewhere. In that case the quote cannot prove a typo.
		if form.target[w[4]:w[5]] != "prefix" && preservedPrefixRE.MatchString(form.target) {
			return fields
		}
		open, _ := utf8.DecodeRuneInString(form.target[w[2]:w[3]])
		close, _ := utf8.DecodeRuneInString(form.target[w[6]:w[7]])
		if commandQuotePair(open, close) {
			fields = append(fields, typoField{rule: "pathspec", source: &typoSpan{m[2], m[3]}, target: &typoSpan{w[4], w[5]}})
		}
	}
	return fields
}
