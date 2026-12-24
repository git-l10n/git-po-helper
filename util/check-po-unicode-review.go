package util

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Compare only unambiguous, decoded forms of the same template message.
func (f unicodeField) references(snap *templateSnapshot, base, head *translationCatalog) (source, previous string, comparable bool) {
	if f.key.SourceField == "Header msgstr" {
		if base != nil && head != nil && len(base.header) == 1 && len(head.header) == 1 {
			return "", base.header[0], true
		}
		return "", "", false
	}
	if snap == nil {
		return "", "", false
	}
	var idx messageIndex
	key, plural := idx.recordSource(f.key)
	t, _, ok := snap.messages.lookup(key)
	if !ok || t.MsgIDPlural != plural || f.key.HasForm != (plural != "") || idx.literals[key] != snap.messages.literals[key] {
		return "", "", false
	}
	if !f.key.HasForm {
		source = f.key.MsgID
	} else if head != nil && head.distribution.known && f.key.Form >= 0 {
		form := uint64(f.key.Form)
		d := head.distribution
		if one, err := d.expr.eval(1, 64); err == nil && d.hits[form] > 0 {
			if form != one {
				source = f.key.MsgIDPlural
			} else if d.hits[form] == 1 {
				source = f.key.MsgID
			}
		}
	}
	if base == nil || head == nil || f.key.HasForm && !comparablePlurals(base, head) {
		return source, "", false
	}
	a, left := base.matchedState(t, snap.messages)
	b, right := head.matchedState(t, snap.messages)
	i := f.key.Form
	if a == translationUnknown || b == translationUnknown || i < 0 || i >= len(left.forms) || i >= len(right.forms) || right.forms[i] != f.value {
		return source, "", false
	}
	return source, left.forms[i], true
}

type unicodeScope struct {
	code rune
	text string
}

func (m unicodeMark) scope(value string) unicodeScope {
	key := unicodeScope{code: m.code, text: m.token}
	if m.stop > 0 {
		key.text = value[m.offset:m.stop]
	}
	return key
}

// Reserve identical trailing occurrences before matching the remaining
// controls in order. Otherwise inserting a mark near the beginning of a
// form could point the diagnostic at an unchanged mark near its end.
func (f unicodeField) matchedMarks(value string) []bool {
	matched := make([]bool, len(f.marks))
	if value == "" {
		return matched
	}
	prefix := 0
	for prefix < len(value) && prefix < len(f.value) && value[prefix] == f.value[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(value)-prefix && suffix < len(f.value)-prefix && value[len(value)-1-suffix] == f.value[len(f.value)-1-suffix] {
		suffix++
	}
	counts := make(map[unicodeScope]int)
	trailing := make(map[int]unicodeScope)
	for _, m := range scanControls(value) {
		if m.rule != invisibleRule {
			continue
		}
		if m.offset >= len(value)-suffix {
			trailing[m.offset+len(f.value)-len(value)] = m.scope(value)
		} else {
			counts[m.scope(value)]++
		}
	}
	for i, m := range f.marks {
		key := m.scope(f.value)
		if trailing[m.offset] == key {
			matched[i] = true
			continue
		}
		if counts[key] > 0 {
			counts[key]--
			matched[i] = true
		}
	}
	return matched
}

func (f unicodeField) normalLayout(m unicodeMark) bool {
	if m.code == zeroWidthSpace {
		return f.wordBreak(m)
	}
	lang, _, _ := strings.Cut(f.key.Locale, "_")
	switch lang {
	case "ar", "fa", "he", "ur", "yi", "ps":
		if isolate(m.code) {
			return true
		}
		before, _ := utf8.DecodeLastRuneInString(f.value[:m.offset])
		after, _ := utf8.DecodeRuneInString(f.value[m.offset+utf8.RuneLen(m.code):])
		if m.code == '\u200e' || m.code == '\u200f' || m.code == '\u061c' {
			return !(before < 128 && after < 128 && unicode.IsLetter(before) && unicode.IsLetter(after))
		}
		if m.code == '\u200c' || m.code == '\u200d' {
			return unicode.IsLetter(before) && unicode.IsLetter(after) && before > 127 && after > 127
		}
	}
	return false
}

// Exceptions are compiled into the checker. Never load them from a PR.
// Each reviewed spelling covers only one exact occurrence.
type unicodeException struct {
	locale        string
	message       messageKey
	plural, field string
	code          rune
	position      int
}

var unicodeExceptions = map[unicodeException]string{}

func (m unicodeMark) excepted(k FormatFindingKey) bool {
	if m.code == 0 || m.rule == bidiRule || len(unicodeExceptions) == 0 {
		return false
	}
	if m.rule == controlRule && !strings.ContainsRune(k.MsgID, m.code) && !strings.ContainsRune(k.MsgIDPlural, m.code) {
		return false
	}
	exception := unicodeException{k.Locale, messageKey{k.HasContext, k.Context, k.MsgID}, k.MsgIDPlural, k.SourceField, m.code, m.position}
	return strings.TrimSpace(unicodeExceptions[exception]) != ""
}

func reviewUnicode(fields []unicodeField, snap *templateSnapshot, base, head *translationCatalog, out *FormatFindings) {
	for _, f := range fields {
		source, previous, comparable := f.references(snap, base, head)
		if comparable && previous == f.value {
			continue
		}
		skip, original := f.matchedMarks(previous), f.matchedMarks(source)
		for i, m := range f.marks {
			override := m.code == '\u202d' || m.code == '\u202e'
			skip[i] = skip[i] || m.excepted(f.key) || !override && (original[i] || f.normalLayout(m))
		}
		display := redactUnicodeURLs(f.value)
		for i := 0; i < len(f.marks); {
			if skip[i] {
				i++
				continue
			}
			m := f.marks[i]
			if m.code == zeroWidthSpace {
				m, i = f.zeroWidthRun(i, skip)
			} else {
				m.review = m.code == '\u202d' || m.code == '\u202e'
				m.warning = !m.review
				i++
			}
			if comparable {
				m.evidence = "added or changed"
			} else {
				m.evidence = "static check, no comparable baseline"
			}
			m.add(out, f.key, display)
		}
	}
}
