package util

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/dict"
	"github.com/git-l10n/git-po-helper/flag"
)

type CheckPoEntryFunc func(string, string, string) ([]string, bool)

// typoForm identifies a translation and keeps its original entry metadata
// (including context, flags in Comments and the msgid line number).
type typoForm struct {
	locale         string
	entry          *GettextEntry
	form           int
	source, target string
}

func newTypoForm(locale string, entry *GettextEntry, form int) typoForm {
	source := entry.MsgID
	if form > 0 {
		source = entry.MsgIDPlural
	}
	return typoForm{locale, entry, form, poUnescape(source), poUnescape(entry.MsgStr[form])}
}

// Offsets are half-open UTF-8 byte offsets into the unescaped form.
// A nil span on a populated side means the field could not be located.
type typoSpan struct{ start, end int }

type typoFinding struct {
	rule               string
	expected, observed string
	source, target     *typoSpan
}

func (f typoFinding) word() string {
	if f.expected != "" {
		return f.expected
	}
	return f.observed
}

func checkTyposInPo(locale string, po *GettextPO) ([]string, bool) {
	mode := flag.ReportTypos()
	if mode == flag.ReportIssueNone {
		return nil, true
	}
	checkCase := flag.CheckInitialLetterCase()
	var msgs []string
	for i := range po.Entries {
		entry := &po.Entries[i]
		if entry.Obsolete {
			continue
		}
		for i := range entry.MsgStr {
			form := newTypoForm(locale, entry, i)
			findings := evaluateTypoForm(form, checkCase)
			msgs = append(msgs, renderTypoFindings(form, findings)...)
		}
	}
	return msgs, len(msgs) == 0 || mode != flag.ReportIssueError
}

/*
 * Some languages do not use space character to separate words, so
 * when grep keep words (ascii characters) from the translated message,
 * we need to make sure the extracted message is a proper segment of the
 * original message. E.g. in vi (Vietnamese) translation, has an entry
 * like below:
 *
 *     msgid: create/reset and checkout a branch
 *     msgstr: tạo/đặt_lại và checkout một nhánh"
 *
 * When searching keep words in msgstr, we may get a variable like
 * keep word "t_l", but by checking boundary of the word (đặt_lại),
 * we can exclude this false positive matching result.
 *
 * But for bg (Bulgarian) translations, the "<>" around the placeholders
 * are removed, we should turn off this check for bg translations.
 */
func isCorrectSentenceSegmentation(str, substr string) error {
	var (
		r    rune
		size int
	)
	idx := strings.Index(str, substr)
	if idx < 0 {
		return fmt.Errorf("substr %s not in %s", substr, str)
	}
	head := str[0:idx]
	tail := str[idx+len(substr):]
	if len(head) != 0 {
		r, size = utf8.DecodeLastRuneInString(head)
		if size > 1 {
			if !unicode.IsPunct(r) && !unicode.IsSymbol(r) && !unicode.IsSpace(r) {
				return fmt.Errorf("find leading unicode frag: %v", r)
			}
		}
	}
	if len(tail) != 0 {
		r, size = utf8.DecodeRuneInString(tail)
		if size > 1 {
			if !unicode.IsPunct(r) && !unicode.IsSymbol(r) && !unicode.IsSpace(r) {
				return fmt.Errorf("find trailing unicode frag: %v", r)
			}
		}
	}
	return nil
}

// Record the original token spelling only for a unique set member.
func recordKeepWord(words map[string]string, key, literal string) {
	if _, exists := words[key]; exists {
		literal = ""
	}
	words[key] = literal
}

func findMismatchedVariables(locale, src, target string) []typoFinding {
	var (
		srcMap     = make(map[string]string)
		targetMap  = make(map[string]string)
		mismatched []typoFinding
	)

	for _, key := range dict.FindKeepWords(src) {
		literal := key
		if dict.IsShortGitConfigLike(key) {
			continue
		}
		if strings.HasPrefix(key, "${") && strings.HasSuffix(key, "}") {
			key = "$" + key[2:len(key)-1]
		}
		recordKeepWord(srcMap, key, literal)
	}
	hasSource := func(word string) bool {
		_, ok := srcMap[word]
		return ok
	}
	for _, key := range dict.FindKeepWords(target) {
		literal := key
		if dict.IsShortGitConfigLike(key) {
			continue
		}
		switch locale {
		case "bg":
			// Bulgarian (bg) translations removed "<>" boundary characters,
			// so we should not check boundary characters.
		case "vi", "sv":
			// For vi (Vietnamese), sv (Swedish) translations, check the
			// boundary characters for false positive matches.
			fallthrough
		default:
			if err := isCorrectSentenceSegmentation(target, key); err != nil {
				continue
			}
		}
		if strings.HasPrefix(key, "${") && strings.HasSuffix(key, "}") {
			key = "$" + key[2:len(key)-1]
		}
		key = dict.SmudgeKeepWord(locale, key, hasSource)
		recordKeepWord(targetMap, key, literal)
	}

	for key, literal := range srcMap {
		if _, found := targetMap[key]; !found {
			mismatched = append(mismatched, typoFinding{rule: "keep-word", expected: key, source: uniqueLiteralSpan(src, literal)})
		}
	}
	for key, literal := range targetMap {
		if _, found := srcMap[key]; !found {
			mismatched = append(mismatched, typoFinding{rule: "keep-word", observed: key, target: uniqueLiteralSpan(target, literal)})
		}
	}
	sort.Slice(mismatched, func(i, j int) bool { return mismatched[i].word() < mismatched[j].word() })
	return mismatched
}

func evaluateTypoForm(form typoForm, checkCase bool) []typoFinding {
	msgID, msgStr := form.source, form.target
	if msgID == "" || msgStr == "" {
		return nil
	}
	var findings []typoFinding
	if checkCase && initialLetterCaseMismatch(msgID[0], msgStr[0]) {
		findings = append(findings, typoFinding{rule: "initial-case", expected: msgID[:1], observed: msgStr[:1],
			source: &typoSpan{0, 1}, target: &typoSpan{0, 1}})
	}

	if smudgeMaps, ok := dict.SmudgeMaps[form.locale]; ok {
		for _, smudgeMap := range smudgeMaps {
			if re, ok := smudgeMap.Pattern.(*regexp.Regexp); ok {
				if smudgeMap.Reverse {
					msgID = re.ReplaceAllString(msgID, smudgeMap.Replace)
				} else {
					msgStr = re.ReplaceAllString(msgStr, smudgeMap.Replace)
				}
			} else {
				if smudgeMap.Reverse {
					msgID = strings.Replace(
						msgID,
						smudgeMap.Pattern.(string),
						smudgeMap.Replace,
						-1)
				} else {
					msgStr = strings.Replace(
						msgStr,
						smudgeMap.Pattern.(string),
						smudgeMap.Replace,
						-1)
				}
			}
		}
	}

	for _, re := range dict.GlobalSkipPatterns {
		if re.Pattern.MatchString(msgID) {
			msgID = re.Pattern.ReplaceAllString(msgID, re.Replace)
		}
		if re.Pattern.MatchString(msgStr) {
			msgStr = re.Pattern.ReplaceAllString(msgStr, re.Replace)
		}
	}

	for _, finding := range findMismatchedVariables(form.locale, msgID, msgStr) {
		if form.source != msgID {
			finding.source = nil
		}
		if form.target != msgStr {
			finding.target = nil
		}
		findings = append(findings, finding)
	}
	return findings
}

// Only claim a byte range for a literal extracted by the matcher.
func uniqueLiteralSpan(original, key string) *typoSpan {
	if key == "" || strings.Count(original, key) != 1 {
		return nil
	}
	start := strings.Index(original, key)
	return &typoSpan{start, start + len(key)}
}

func renderTypoFindings(form typoForm, findings []typoFinding) []string {
	if len(findings) == 0 {
		return nil
	}
	var msgs, words []string
	for _, finding := range findings {
		switch finding.rule {
		case "initial-case":
			msgs = append(msgs, "initial letter case mismatch")
		case "keep-word":
			words = append(words, finding.word())
		}
	}
	if len(words) > 0 {
		msgs = append(msgs, "mismatched patterns: "+strings.Join(words, ", "))
	}
	return append(msgs, ">> msgid: "+form.source, ">> msgstr: "+form.target, "")
}

func initialLetterCaseMismatch(source, target byte) bool {
	sourceUpper := 'A' <= source && source <= 'Z'
	sourceLower := 'a' <= source && source <= 'z'
	targetUpper := 'A' <= target && target <= 'Z'
	targetLower := 'a' <= target && target <= 'z'
	return sourceUpper && targetLower || sourceLower && targetUpper
}
