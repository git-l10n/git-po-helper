package util

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/dict"
)

var enumOptionRE = regexp.MustCompile(`(--show-current-patch|--recurse-submodules)=([\pL\pM\pN_-]*)`)
var enumCommandPrefixRE = regexp.MustCompile(`\bgit(?:[ \t]+[A-Za-z0-9_-]+)+[ \t]+$`)

// A quoted option or command delimits the argument independently of sentence
// punctuation. Outside such a quotation a colon may introduce an explanation.
func quotedEnumEnd(text string, start, end int) int {
	prefix := text[:start]
	if cmd := enumCommandPrefixRE.FindStringIndex(prefix); cmd != nil {
		prefix = prefix[:cmd[0]]
	}
	open := commandOpeningQuote(prefix)
	if open == 0 {
		return end
	}
	argEnd := -1
	for offset, r := range text[end:] {
		if r == '\n' || r == '\r' {
			break
		}
		at := end + offset
		if commandQuotePair(open, r) {
			if argEnd >= 0 {
				return argEnd
			}
			return at
		}
		if unicode.IsSpace(r) && argEnd < 0 {
			argEnd = at
		}
		if commandOpeningQuote(string(r)) != 0 {
			break
		}
	}
	return end
}

type longOptionValue struct {
	key   string
	value typoSpan
	meta  bool
}

func optionStartsAt(text string, start int) bool {
	if start == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[:start])
	return inlineBoundary(r)
}

func longOptionValues(text, locale string, source bool) ([]typoExample, []longOptionValue) {
	var examples []typoExample
	var fields []longOptionValue
	add := func(key string, start, end int, meta bool) {
		value := text[start:end]
		if meta {
			value = "<...>"
		}
		examples = append(examples, typoExample{kind: "long-option", tokens: []string{key, value}, anchors: []string{key}})
		fields = append(fields, longOptionValue{key, typoSpan{start, end}, meta})
	}
	for _, m := range enumOptionRE.FindAllStringSubmatchIndex(text, -1) {
		if !optionStartsAt(text, m[0]) {
			continue
		}
		if next, _ := utf8.DecodeRuneInString(text[m[5]:]); m[5] < len(text) && !unicode.IsSpace(next) {
			m[5] = quotedEnumEnd(text, m[0], m[5])
			m[1] = m[5]
		}
		tail := text[m[1]:]
		if m[4] == m[5] && (source || strings.TrimSpace(tail) != "") {
			continue // A quote or other unsupported syntax might introduce a value.
		}
		if tail != "" {
			r, _ := utf8.DecodeRuneInString(tail)
			if !inlineBoundary(r) && r != ':' && r != '.' {
				continue
			}
		}
		option, value := text[m[2]:m[3]], text[m[4]:m[5]]
		if source {
			// Only documented literal arguments establish a constraint.
			switch option {
			case "--show-current-patch":
				if value != "diff" && value != "raw" {
					continue
				}
			case "--recurse-submodules":
				switch value {
				case "on-demand", "check", "only", "no", "yes":
				default:
					continue
				}
			}
		}
		add(option, m[4], m[5], false)
	}
	const prefix = "--filter=blob:limit="
	if strings.Contains(text, prefix) {
		for _, m := range dict.FindKeepWordRanges(text) {
			word := text[m[0]:m[1]]
			if !strings.HasPrefix(word, prefix) || !optionStartsAt(text, m[0]) {
				continue
			}
			value := word[len(prefix):]
			meta := strings.HasPrefix(value, "<") && strings.IndexByte(value, '>') == len(value)-1
			if !source && !meta {
				// Mark a possible locale-specific slot. The paired source
				// must independently prove it expects a metavar.
				meta = dict.SmudgeKeepWord(locale, word, func(key string) bool {
					return key == prefix+"<...>"
				}) == prefix+"<...>"
			}
			add(prefix[:len(prefix)-1], m[0]+len(prefix), m[1], meta)
		}
		if !source {
			end := len(strings.TrimRight(text, " \t\r\n"))
			if strings.HasSuffix(text[:end], prefix) && optionStartsAt(text, end-len(prefix)) {
				add(prefix[:len(prefix)-1], end, end, false)
			}
		}
	}
	return examples, fields
}

func longOptionFields(form typoForm) []typoField {
	source, before := longOptionValues(form.source, form.locale, true)
	if len(source) == 0 {
		return nil
	}
	target, after := longOptionValues(form.target, form.locale, false)
	var fields []typoField
	for i, p := range pairTypoExamples(source, target) {
		if p.target < 0 {
			continue
		}
		left, right := &before[i], &after[p.target]
		f := typoField{rule: left.key + " value", source: &left.value}
		if right.value.start == right.value.end {
			f.missing = true
		} else {
			f.target = &right.value
			f.equivalent = left.meta && right.meta
		}
		fields = append(fields, f)
	}
	return fields
}
