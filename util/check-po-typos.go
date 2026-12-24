package util

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/dict"
	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

type CheckPoEntryFunc func(string, string, string) ([]string, bool)

var activeTypoFieldRules = []typoFieldRule{
	versionFields, manpageFields,
	inlineConfigFields, configCommandFields, longOptionFields, pathspecFields, fixedPathFields, transportFields, rebaseFields, commandPathFields, shortOptionFields, revisionFields, dynamicConfigFields, refspecFields, functionFields, synopsisFields, usageLiteralFields, remoteHeadLeafFields,
}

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
	// Ambiguous legacy set findings retain every candidate for offline review.
	occurrences []*typoSpan
	// A legacy token may overlap a compared field without proving identity.
	reviewOverlap bool
}

func (f typoFinding) word() string {
	if f.expected != "" {
		return f.expected
	}
	return f.observed
}

func (s *checkSession) reportTypos(locale, prompt string, po *GettextPO, file *FileRevision) CheckResult {
	mode := flag.ReportTypos()
	if mode == flag.ReportIssueNone {
		return CheckPassed
	}
	groups := s.policy.typoGroups(locale, po, flag.CheckInitialLetterCase())
	level, result := log.WarnLevel, CheckPassed
	if len(groups) != 0 && mode == flag.ReportIssueError {
		level, result = log.ErrorLevel, CheckFailed
	}
	var items []diagnostic
	direct := currentPOFile() != nil && s.invocation != nil && s.invocation.ReportFormat != ""
	var fixes []patternFix
	for _, group := range groups {
		for _, issue := range group.issues {
			currentPOFile().count("pattern", issue.rule, level, 1)
		}
		if direct {
			items = append(items, group.excerpts()...)
			for _, issue := range group.issues {
				fixes = append(fixes, patternFix{len(items) - 1, issue.rule, issue.fix()})
			}
		} else {
			items = append(items, group.diagnostics()...)
		}
	}
	attachPatternFixes(items, fixes, log.IsLevelEnabled(log.DebugLevel))
	var advice []diagnosticDetail
	if r := s.report; r != nil && len(items) > 0 && file.blobOID != "" {
		key := catalogRevision{file.blobOID, file.File}
		previous := r.patterns[key]
		if previous == "" {
			r.patterns[key] = prompt
			if result == CheckFailed {
				r.failures = append(r.failures, fmt.Sprintf("%s: %s", prompt, reportCount(len(items), "pattern issue")))
			}
		}
		if !log.IsLevelEnabled(log.DebugLevel) {
			if previous != "" {
				reportDiagnostics("msgid/msgstr pattern check", level, reportAlways, prompt, []diagnostic{{Message: fmt.Sprintf("%s unchanged from %s", reportCount(len(items), "issue"), previous)}})
				return result
			}
			advice = sharedPatternFix(items)
		}
	}
	reportDiagnostics("msgid/msgstr pattern check", level, reportAlways, prompt, items, advice...)
	return result
}

func (p projectPolicy) typoGroups(locale string, po *GettextPO, checkCase bool) []typoGroup {
	var groups []typoGroup
	for i := range po.Entries {
		entry := &po.Entries[i]
		if entry.Obsolete {
			continue
		}
		for i := range entry.MsgStr {
			form := newTypoForm(locale, entry, i)
			checked := form
			if p != genericProject {
				checked.target = joinSplitHostnames(form.source, form.target)
			}
			findings := evaluateTypoForm(checked, checkCase, activeTypoFieldRules...)
			if len(findings) != 0 {
				groups = append(groups, groupTypoFindings(form, findings))
			}
		}
	}
	return groups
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
func isCorrectSentenceSegmentation(str string, start, end int) error {
	var (
		r    rune
		size int
	)
	head := str[:start]
	tail := str[end:]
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

// A localized comma after the same standalone option is evidence that the
// comma introducing an English prose clause belongs to the sentence.
var proseLead = regexp.MustCompile(`^[ \t]*[\pL][\pL \t-]*[ \t]+$`)
var localizedCommaClause = regexp.MustCompile(`^[，、،][ \t]*[\pL]`)
var proseClause = regexp.MustCompile(`^[ \t]+(?:then|but|and|or)\b`)

func localizedOptionComma(src, dst string, start, end int) bool {
	word := src[start:end]
	if !strings.HasSuffix(word, "=<...>,") || !strings.HasPrefix(word, "--") ||
		!proseClause.MatchString(src[end:]) {
		return false
	}
	option := strings.TrimSuffix(word, ",")
	line := src[strings.LastIndexByte(src[:start], '\n')+1 : start]
	if !proseLead.MatchString(line) || commandPathRE.MatchString(line) {
		return false
	}
	if strings.Count(src, option) != 1 || strings.Count(dst, option) != 1 {
		return false
	}
	at := strings.Index(dst, option)
	tail := dst[at+len(option):]
	return optionStartsAt(dst, at) && localizedCommaClause.MatchString(tail)
}

func findMismatchedVariables(locale string, src, target mappedText) []typoFinding {
	var (
		srcMap     = make(map[string][]*typoSpan)
		targetMap  = make(map[string][]*typoSpan)
		mismatched []typoFinding
	)

	for _, m := range dict.FindKeepWordRanges(src.text) {
		if localizedOptionComma(src.text, target.text, m[0], m[1]) {
			m[1]--
		}
		key := src.text[m[0]:m[1]]
		if dict.IsShortGitConfigLike(key) {
			continue
		}
		if strings.HasPrefix(key, "${") && strings.HasSuffix(key, "}") {
			key = "$" + key[2:len(key)-1]
		}
		srcMap[key] = append(srcMap[key], src.origin(m[0], m[1]))
	}
	hasSource := func(word string) bool {
		_, ok := srcMap[word]
		return ok
	}
	for _, m := range dict.FindKeepWordRanges(target.text) {
		key := target.text[m[0]:m[1]]
		if strings.HasSuffix(key, "=<...>.") && m[1] == len(target.text) {
			option := key[:len(key)-1]
			// Accept an added full stop only after the corresponding final
			// metavar in prose. Quoted literals and Git commands retain it.
			if hasSource(option) && strings.Count(src.text, option) == 1 && strings.Count(target.text, option) == 1 &&
				strings.HasSuffix(src.text, " "+option) && !commandPathRE.MatchString(target.text) &&
				!commandPathRE.MatchString(src.text) && strings.Contains(strings.TrimSuffix(src.text, " "+option), " ") &&
				commandOpeningQuote(target.text[:m[0]]) == 0 {
				m[1]--
				key = option
			}
		}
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
			// Preserve the legacy set-level decision based on the first
			// spelling, but only attach evidence for complete occurrences.
			first := strings.Index(target.text, key)
			if isCorrectSentenceSegmentation(target.text, first, first+len(key)) != nil ||
				isCorrectSentenceSegmentation(target.text, m[0], m[1]) != nil {
				continue
			}
		}
		if strings.HasPrefix(key, "${") && strings.HasSuffix(key, "}") {
			key = "$" + key[2:len(key)-1]
		}
		key = dict.SmudgeKeepWord(locale, key, hasSource)
		targetMap[key] = append(targetMap[key], target.origin(m[0], m[1]))
	}

	for key, spans := range srcMap {
		if _, found := targetMap[key]; !found {
			f := typoFinding{rule: "keep-word", expected: key}
			if len(spans) == 1 {
				f.source = spans[0]
			} else {
				f.occurrences = spans
			}
			mismatched = append(mismatched, f)
		}
	}
	for key, spans := range targetMap {
		if _, found := srcMap[key]; !found {
			f := typoFinding{rule: "keep-word", observed: key}
			if len(spans) == 1 {
				f.target = spans[0]
			} else {
				f.occurrences = spans
			}
			mismatched = append(mismatched, f)
		}
	}
	sort.Slice(mismatched, func(i, j int) bool { return mismatched[i].word() < mismatched[j].word() })
	return mismatched
}

func evaluateTypoForm(form typoForm, checkCase bool, rules ...typoFieldRule) []typoFinding {
	msgID, msgStr := form.source, form.target
	if msgID == "" || msgStr == "" {
		return nil
	}
	var findings []typoFinding
	if checkCase && initialLetterCaseMismatch(msgID[0], msgStr[0]) {
		findings = append(findings, typoFinding{rule: "initial-case", expected: msgID[:1], observed: msgStr[:1],
			source: &typoSpan{0, 1}, target: &typoSpan{0, 1}})
	}

	src, dst := normalizeTypoText(form)
	legacy := findMismatchedVariables(form.locale, src, dst)
	var fields []typoField
	for _, rule := range rules {
		fields = append(fields, rule(form)...)
	}
	return append(findings, compareTypoFields(form, fields, legacy)...)
}

// Each affected form owns one excerpt pair, regardless of the number of
// findings. Keep excerpts separate from diagnostics even for multiline text.
type typoGroup struct {
	form   typoForm
	issues []typoIssue
}

type typoIssue struct {
	rule    string
	message string
	// Field values are Go-quoted so even an empty value differs from
	// an absent comparison, and the original score signature is reversible.
	expected, found string
}

func groupTypoFindings(form typoForm, findings []typoFinding) typoGroup {
	var issues []typoIssue
	var words, overlaps []string
	for _, finding := range findings {
		switch finding.rule {
		case "initial-case":
			issues = append(issues, typoIssue{rule: finding.rule, message: "initial letter case mismatch"})
		case "keep-word":
			words = append(words, finding.word())
			if finding.reviewOverlap {
				overlaps = append(overlaps, finding.word())
			}
		default:
			issues = append(issues, typoIssue{
				rule:     finding.rule,
				message:  finding.rule,
				expected: strconv.Quote(finding.expected),
				found:    strconv.Quote(finding.observed),
			})
		}
	}
	if len(words) > 0 {
		issues = append(issues, typoIssue{rule: "keep-word", message: "mismatched patterns: " + strings.Join(words, ", ")})
	}
	if len(overlaps) > 0 {
		issues = append(issues, typoIssue{rule: "field-overlap", message: "field overlap needs review: " + strings.Join(overlaps, ", ")})
	}
	return typoGroup{form: form, issues: issues}
}

// Each rule owns its advice, even when several findings share an excerpt.
type patternFix struct {
	last  int // index of the diagnostic carrying this form's excerpt
	rule  string
	lines []string
}

func (issue typoIssue) fix() []string {
	switch {
	case issue.expected != "":
		return []string{"Restore the expected literals and review any other mismatches."}
	case issue.rule == "initial-case":
		return []string{"Check whether the change in capitalization was intentional."}
	default:
		return []string{"Check whether the highlighted patterns changed unintentionally."}
	}
}

func samePatternFix(a, b []string) bool { return slices.Equal(a, b) }

// Walk backwards so only the last occurrence retains the shared advice.
// Keep the original issue order within each excerpt.
func attachPatternFixes(items []diagnostic, fixes []patternFix, verbose bool) {
	if !verbose {
		seen := make(map[string][][]string)
		for i := len(fixes) - 1; i >= 0; i-- {
			f := &fixes[i]
			if f.rule == "" {
				continue
			}
			if slices.ContainsFunc(seen[f.rule], func(lines []string) bool { return samePatternFix(lines, f.lines) }) {
				f.lines = nil
			} else {
				seen[f.rule] = append(seen[f.rule], f.lines)
			}
		}
	}
	for _, f := range fixes {
		if len(f.lines) > 0 {
			d := &items[f.last]
			d.Details = append(d.Details, diagnosticDetail{"Fix", f.lines})
		}
	}
}

// Historical reports keep one recommendation per excerpt, followed by
// the range report's all-or-nothing sharedPatternFix pass.
func (g typoGroup) diagnostics() []diagnostic {
	items := g.excerpts()
	fix := g.issues[0].fix()
	for _, issue := range g.issues[1:] {
		if issue.expected != "" || issue.rule == "initial-case" {
			fix = issue.fix()
		}
	}
	last := &items[len(items)-1]
	last.Details = append(last.Details, diagnosticDetail{"Fix", fix})
	return items
}

func (g typoGroup) excerpts() []diagnostic {
	items := make([]diagnostic, len(g.issues))
	prefix := ""
	if g.form.entry.MsgIDPlural != "" {
		prefix = fmt.Sprintf("msgstr[%d] ", g.form.form)
	}
	for i, issue := range g.issues {
		items[i].Line = g.form.entry.EntryLocation
		items[i].Message = prefix + issue.message
		if issue.expected != "" {
			items[i].Details = []diagnosticDetail{
				{"Expected", []string{issue.expected}},
				{"Found", []string{issue.found}},
			}
		}
	}
	last := &items[len(items)-1]
	last.Details = append(last.Details,
		diagnosticDetail{"Source", strings.Split("\n"+g.form.source, "\n")},
		diagnosticDetail{"Translation", strings.Split("\n"+g.form.target, "\n")})
	return items
}

func initialLetterCaseMismatch(source, target byte) bool {
	sourceUpper := 'A' <= source && source <= 'Z'
	sourceLower := 'a' <= source && source <= 'z'
	targetUpper := 'A' <= target && target <= 'Z'
	targetLower := 'a' <= target && target <= 'z'
	return sourceUpper && targetLower || sourceLower && targetUpper
}
