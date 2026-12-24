package util

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const zeroWidthSpace = '\u200b'

var zeroWidthTokenRE = regexp.MustCompile(`--?[a-zA-Z][a-zA-Z0-9-]*|\b[a-zA-Z][a-zA-Z0-9-]*(?:\.[a-zA-Z][a-zA-Z0-9-]*)+\b`)

// Match on a temporary projection. Each pass visits tokens in byte order,
// keeping the original decoded positions even for several breaks per word.
func locateSplitTokens(value string, marks []unicodeMark) {
	text := strings.ReplaceAll(value, string(zeroWidthSpace), "")
	index, removed := 0, 0
	markInside := func(start, end int, token string) {
		for index < len(marks) {
			m := &marks[index]
			if m.code == zeroWidthSpace {
				pos := m.offset - removed
				if pos >= end {
					break
				}
				if pos > start {
					m.token = token
				}
				removed += utf8.RuneLen(zeroWidthSpace)
			}
			index++
		}
	}
	for _, span := range zeroWidthTokenRE.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		if text[start] != '-' || optionStartsAt(text, start) {
			markInside(start, end, text[start:end])
		}
	}
	index, removed = 0, 0
	for _, span := range commandPathRE.FindAllStringSubmatchIndex(text, -1) {
		markInside(span[0], span[0]+len("git"), "git")
		if span[2] < 0 {
			continue
		}
		cmd := text[span[2]:span[3]]
		if !gitCommandNames[cmd] {
			continue
		}
		markInside(span[2], span[3], text[span[0]:span[3]])
		tail := text[span[1]:]
		if action := commandActionRE.FindStringSubmatchIndex(tail); action != nil && knownCommandAction(cmd, tail[action[2]:action[3]]) {
			start, end := span[1]+action[2], span[1]+action[3]
			markInside(start, end, text[span[0]:end])
		}
	}
	index, removed = 0, 0
	for _, span := range configCommandRE.FindAllStringSubmatchIndex(text, -1) {
		markInside(span[6], span[7], "git config "+text[span[6]:span[7]])
	}
}

func (f unicodeField) wordBreak(m unicodeMark) bool {
	lang, _, _ := strings.Cut(f.key.Locale, "_")
	var script *unicode.RangeTable
	switch lang {
	case "th":
		script = unicode.Thai
	case "km":
		script = unicode.Khmer
	default:
		return false
	}
	left, _ := utf8.DecodeLastRuneInString(f.value[:m.offset])
	right, _ := utf8.DecodeRuneInString(f.value[m.offset+utf8.RuneLen(m.code):])
	return unicode.Is(script, left) && unicode.Is(script, right)
}

// Merge only adjacent reportable occurrences. An exception or a matching
// occurrence in the previous translation must not hide a new neighbour.
func (f unicodeField) zeroWidthRun(i int, skip []bool) (unicodeMark, int) {
	m := f.marks[i]
	j := i + 1
	for j < len(f.marks) && !skip[j] && f.marks[j].code == zeroWidthSpace && f.marks[j].position == m.position+j-i {
		m.end, m.last = f.marks[j].position, f.marks[j].last
		j++
	}
	m.warning = true
	m.reason = "zero-width space"
	if j-i > 1 {
		m.reason = fmt.Sprintf("%d consecutive zero-width spaces", j-i)
	}
	if f.splitGitLiteral(m) {
		m.warning = false
		m.reason += " inside a Git literal"
		m.fix = "Remove U+200B to restore the Git command, option or key."
	} else if m.offset > 0 && f.value[m.offset-1] == ' ' {
		m.reason += " after an ordinary space"
		m.fix = "Remove U+200B and keep the ordinary space."
		if j-i == 2 {
			m.fix = "Remove both zero-width spaces and keep the ordinary space."
		}
	} else if j-i > 1 {
		m.fix = "Remove redundant U+200B characters."
	}
	return m, j
}

func (f unicodeField) splitGitLiteral(m unicodeMark) bool {
	if m.token == "" {
		return false
	}
	// Dotted prose and hostnames can look like configuration keys.
	// Require evidence in the message or a git config command.
	if !strings.Contains(m.token, ".") || strings.HasPrefix(m.token, "git config ") {
		return true
	}
	return strings.Contains(f.key.MsgID, m.token) || strings.Contains(f.key.MsgIDPlural, m.token)
}
