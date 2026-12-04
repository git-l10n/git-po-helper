package util

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// A new line can resume a synopsis at a metavar or an option group.
// Brackets and parentheses also introduce explanatory prose.
var shortUsageArgumentRE = regexp.MustCompile(`^(?:<[\pL\pN_][\pL\pM\pN_.-]*>|--?[a-zA-Z]|--(?:[ \t)\]]|$))`)

// A localized metavar can introduce a continuation when the rest
// of that line consists of argument groups, including an option group.
// Validate the actual nesting and option boundaries in shortUsageTokens.
const shortMetavarWord = `[\pL\pN_][\pL\pM\pN_.-]*`
const shortMultiwordMetavar = `<` + shortMetavarWord + `(?:[ \t]+` + shortMetavarWord + `)+>`

var shortUsageGroupsRE = regexp.MustCompile(`^(?:(?:[\pL\pM\pN_….-]+|` + shortMultiwordMetavar +
	`)[ \t]+)?(?:\[[\pL\pM\pN_….[\]<>|() \t=-]+\][ \t]*)+$`)

// An unquoted example in prose has a proven endpoint when only isolated
// flags follow the command up to the end of the line.
var inlineShortFlagsRE = regexp.MustCompile(`^(?:[ \t]+-(?:[a-zA-Z]|-))+[ \t]*$`)

// Parse standalone command lines and explicitly quoted examples. Restrict
// the scanner to usage syntax; a quoted shell argument or another shell
// command can contain option-like data of its own.
type shortUsageOption struct {
	span typoSpan
	open int // opening bracket of the containing optional group, or -1
}

func shortCommandOptions(text string) ([]typoExample, [][]shortUsageOption) {
	var examples []typoExample
	var options [][]shortUsageOption
	for _, m := range commandPathRE.FindAllStringSubmatchIndex(text, -1) {
		if m[2] < 0 || !gitCommandNames[text[m[2]:m[3]]] {
			continue
		}
		prefix := text[:m[0]]
		line := strings.TrimSpace(prefix[strings.LastIndexByte(prefix, '\n')+1:])
		open := commandOpeningQuote(line)
		end := m[3] + len(strings.SplitN(text[m[3]:], "\n", 2)[0])
		if open == 0 && line != "" && line != "$" {
			prev, _ := utf8.DecodeLastRuneInString(prefix)
			if !inlineBoundary(prev) || !inlineShortFlagsRE.MatchString(text[m[3]:end]) {
				continue
			}
		} else if open == 0 {
			// Usage synopses wrap groups and metavariables onto later lines.
			// Require a usage delimiter before absorbing another line.
			for end < len(text) {
				next := strings.SplitN(text[end+1:], "\n", 2)[0]
				tail := strings.TrimLeft(next, " \t")
				syntax := tail != "" && strings.ContainsRune("[<(", rune(tail[0])) &&
					shortUsageArgumentRE.MatchString(strings.TrimLeft(tail, "[( \t"))
				if !syntax && !(strings.Contains(tail, "[-") && shortUsageGroupsRE.MatchString(tail)) {
					break
				}
				end += 1 + len(next)
			}
		} else {
			closed := false
			for off := range text[m[3]:end] {
				if commandEnds(prefix, text[m[3]+off:end]) {
					end = m[3] + off
					closed = true
					break
				}
			}
			if !closed {
				continue
			}
		}
		if end > m[3] && !strings.ContainsRune(" \t\n", rune(text[m[3]])) {
			continue
		}
		spans, ok := shortUsageTokens(text, m[3], end)
		if !ok {
			continue
		}
		name := text[m[2]:m[3]]
		ex := typoExample{kind: name, anchors: []string{name}, tokens: []string{name}}
		for _, opt := range spans {
			token := text[opt.span.start:opt.span.end]
			if opt.open >= 0 && text[opt.span.start] != '[' {
				token = "[" + token + "]"
			}
			ex.tokens = append(ex.tokens, token)
		}
		examples = append(examples, ex)
		options = append(options, spans)
	}
	return examples, options
}

func shortUsageTokens(text string, start, end int) ([]shortUsageOption, bool) {
	var spans []shortUsageOption
	var groups []int
	for i := start; i < end; {
		switch text[i] {
		case ' ', '\t', '\n':
			i++
		case '|':
			if len(groups) == 0 {
				return nil, false // shell pipeline
			}
			i++
		case '[', '(':
			groups = append(groups, i)
			i++
		case ']', ')':
			if len(groups) == 0 || (text[groups[len(groups)-1]] == '[') != (text[i] == ']') {
				return nil, false
			}
			groups = groups[:len(groups)-1]
			i++
		default:
			word := i
			for i < end && !strings.ContainsRune(" \t\n[]()|", rune(text[i])) {
				r, size := utf8.DecodeRuneInString(text[i:end])
				if strings.ContainsRune("'\x22`\\;&$「」『』«»“”„‘’", r) {
					return nil, false
				}
				i += size
			}
			token := text[word:i]
			if token == "--" && strings.HasPrefix(text[i:end], "[no-]") {
				continue // prefix of a negatable long option, not an argument separator
			}
			if len(token) > 2 && token[0] == '-' && token[1] != '-' {
				// Combined flags and attached arguments need command-specific
				// parsing before absence of an individual flag can be proven.
				return nil, false
			}
			if len(token) != 2 || token[0] != '-' ||
				!(token[1] == '-' || token[1] >= 'a' && token[1] <= 'z' || token[1] >= 'A' && token[1] <= 'Z') {
				continue
			}
			span := typoSpan{word, i}
			if word > start && text[word-1] == '[' && i < end && text[i] == ']' {
				span.start--
				span.end++
			}
			open := -1
			for g := len(groups) - 1; g >= 0; g-- {
				if text[groups[g]] == '[' {
					open = groups[g]
					break
				}
			}
			spans = append(spans, shortUsageOption{span, open})
			if token == "--" {
				// All subsequent arguments may be pathnames beginning with '-'.
				return spans, true
			}
		}
	}
	return spans, len(groups) == 0
}

func shortOptionFields(form typoForm) []typoField {
	src, from := shortCommandOptions(form.source)
	dst, to := shortCommandOptions(form.target)
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		if pair.target < 0 {
			continue
		}
		var unmatched []*shortUsageOption
		target := to[pair.target]
		used := make([]bool, len(target))
		for k := range from[i] {
			s := &from[i][k]
			matched := false
			for j, d := range target {
				if !used[j] && form.source[s.span.start:s.span.end] == form.target[d.span.start:d.span.end] && (s.open >= 0) == (d.open >= 0) {
					used[j], matched = true, true
					// An intact flag explains no legacy mismatch. Claiming
					// it could attach an unrelated, unlocated long option.
					break
				}
			}
			if !matched {
				unmatched = append(unmatched, s)
			}
		}
		// Pair otherwise identical flags before considering substitutions.
		// Compare the bracket itself, keeping the localized argument free.
		left := unmatched[:0]
		for _, s := range unmatched {
			matched := false
			for j, d := range target {
				if used[j] || form.source[s.span.start:s.span.end] != form.target[d.span.start:d.span.end] {
					continue
				}
				field := typoField{rule: "git optional argument group", source: &s.span}
				if s.open >= 0 {
					field.source = &typoSpan{s.open, s.open + 1}
					field.missing = true
				} else {
					field.target = &typoSpan{d.open, d.open + 1}
				}
				fields = append(fields, field)
				used[j], matched = true, true
				break
			}
			if !matched {
				left = append(left, s)
			}
		}
		unmatched = left
		var remaining []*typoSpan
		for j := range target {
			if !used[j] {
				remaining = append(remaining, &target[j].span)
			}
		}
		for _, s := range unmatched {
			field := typoField{rule: "git short option or separator", source: &s.span}
			switch {
			case len(remaining) == 0:
				field.missing = true
			case len(unmatched) == 1 && len(remaining) == 1:
				field.target = remaining[0]
			default:
				continue
			}
			fields = append(fields, field)
		}
	}
	return fields
}
