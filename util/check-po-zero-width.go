package util

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const zeroWidthSpace = '\u200b'

var splitOptionRE = regexp.MustCompile(`--?[a-zA-Z][a-zA-Z0-9-]*`)
var dottedNameRE = regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9-]*(?:\.[a-zA-Z][a-zA-Z0-9-]*)+\b`)

// A URL or email address can even contain a documented key such as
// user.name. Check the occurrence, not just the spelling.
func addressName(text string, start, end int) bool {
	return start > 0 && strings.ContainsRune("/@", rune(text[start-1])) ||
		end < len(text) && strings.ContainsRune("/@", rune(text[end]))
}

func documentedConfigKey(name string) bool {
	key := strings.ToLower(name)
	if gitConfigNames[key] {
		return true
	}
	// Match a documented subsection such as remote.<name>.url.
	first, last := strings.IndexByte(key, '.'), strings.LastIndexByte(key, '.')
	return first >= 0 && last > first && gitConfigNames[key[:first]+".*"+key[last:]]
}

// Match a whole name. A key mentioned only as a URL host in the source
// does not establish that the translation contains a configuration key.
func sourceName(text, name string, allowAddress bool) bool {
	for _, span := range dottedNameRE.FindAllStringIndex(text, -1) {
		if text[span[0]:span[1]] == name && (allowAddress || !addressName(text, span[0], span[1])) {
			return true
		}
	}
	return false
}

var splitNameRE = regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9.\x{200B}-]*[a-zA-Z0-9]\b`)

// The legacy spelling check also compares dotted names. Avoid a second
// error for an otherwise unchanged host. Keep actual spelling changes,
// config keys and the original text used for diagnostic excerpts intact.
func joinSplitHostnames(source, target string) string {
	if !strings.ContainsRune(target, zeroWidthSpace) || !strings.Contains(target, ".") {
		return target
	}
	var b strings.Builder
	last := 0
	for _, span := range splitNameRE.FindAllStringIndex(target, -1) {
		start, end := span[0], span[1]
		word := target[start:end]
		if !strings.ContainsRune(word, zeroWidthSpace) || !strings.Contains(word, ".") {
			continue
		}
		name := strings.ReplaceAll(word, string(zeroWidthSpace), "")
		if !sourceName(source, name, true) || documentedConfigKey(name) && !addressName(target, start, end) {
			continue
		}
		b.WriteString(target[last:start])
		b.WriteString(name)
		last = end
	}
	if last == 0 {
		return target
	}
	b.WriteString(target[last:])
	return b.String()
}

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
	for _, span := range splitOptionRE.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		if optionStartsAt(text, start) {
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
	// A complete dotted name takes precedence over an embedded command
	// word (e.g. git.example.org). Explicit Git syntax also permits custom keys.
	for _, span := range dottedNameRE.FindAllStringIndex(text, -1) {
		start, end := span[0], span[1]
		name := text[start:end]
		if addressName(text, start, end) {
			markInside(start, end, "")
		} else if strings.HasPrefix(text[end:], "=") && gitDashC.MatchString(text[:start]) {
			markInside(start, end, "git config "+name)
		} else {
			markInside(start, end, name)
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
	if !strings.Contains(m.token, ".") || strings.HasPrefix(m.token, "git config ") {
		return true
	}
	return documentedConfigKey(m.token) &&
		(sourceName(f.key.MsgID, m.token, false) || sourceName(f.key.MsgIDPlural, m.token, false))
}
