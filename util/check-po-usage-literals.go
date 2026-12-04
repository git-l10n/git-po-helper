package util

import (
	"regexp"
	"sort"
	"strings"
)

// A complete synopsis supplies a command owner for optional arguments. The
// lexer consumes the negation prefix as part of the option, and skips the
// entire metavar even when its translation contains several words.
var usageTokenRE = regexp.MustCompile(`<[^<>\n]+>|--(?:\[no-\])?[\pL\pN][\pL\pM\pN_-]*|[][]`)

type usageOption struct {
	span                     typoSpan
	optional, spaced, joined bool
}

func usageOptions(text string) map[string][]usageOption {
	options := make(map[string][]usageOption)
	depth := 0
	for _, m := range usageTokenRE.FindAllStringIndex(text, -1) {
		name := text[m[0]:m[1]]
		switch name[0] {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case '-':
			if m[0] > 0 && !strings.ContainsRune(" \t\n[(|", rune(text[m[0]-1])) {
				continue
			}
			tail := text[m[1]:]
			trimmed := strings.TrimLeft(tail, " \t")
			opt := usageOption{span: typoSpan{m[0], m[1]}, optional: depth > 0,
				spaced: len(trimmed) < len(tail) && strings.HasPrefix(trimmed, "<"), joined: strings.HasPrefix(tail, "<")}
			options[name] = append(options[name], opt)
		}
	}
	return options
}

func equivalentUsageOption(name string, source, options map[string][]usageOption) bool {
	base := strings.TrimPrefix(name, "--[no-]")
	if base != name {
		return len(options["--"+base]) > 0 && len(options["--no-"+base]) > 0
	}
	// Git can accept an unambiguous abbreviation. A synopsis is not a
	// complete option inventory, so leave a prefix-only change unscored.
	for candidate := range options {
		if strings.HasPrefix(name, candidate) && len(source[candidate]) == 0 {
			owners := 0
			for full := range source {
				if strings.HasPrefix(full, candidate) {
					owners++
				}
			}
			if owners == 1 {
				return true
			}
		}
	}
	base = strings.TrimPrefix(strings.TrimPrefix(name, "--"), "no-")
	return len(options["--[no-]"+base]) > 0
}

var choiceGroupRE = regexp.MustCompile(`\(([^()\[\]]*\|[^()\[\]]*)\)`)
var choiceTokenRE = regexp.MustCompile(`<[^<>]+>|[^|\s]+`)

// Only these command forms use bare alternatives as literal arguments.
// Compare each set locally, allowing permutation and localized metavars.
func usageChoices(text, command string) []typoSpan {
	var spans []typoSpan
	for _, m := range choiceGroupRE.FindAllStringSubmatchIndex(text, -1) {
		prefix := strings.TrimSpace(text[:m[0]])
		if !(command == "history" && strings.HasSuffix(prefix, "--update-refs=") ||
			(command == "bisect" || command == "sparse-checkout") && prefix == "git "+command) {
			continue
		}
		if spans != nil {
			return nil
		}
		spans = []typoSpan{}
		for _, t := range choiceTokenRE.FindAllStringIndex(text[m[2]:m[3]], -1) {
			start, end := m[2]+t[0], m[2]+t[1]
			if text[start] != '<' {
				spans = append(spans, typoSpan{start, end})
			}
		}
	}
	return spans
}

var configUsageActionRE = regexp.MustCompile(`^git[ \t]+config[ \t]+(list|rename-section|remove-section)[ \t]+\[`)
var shortFlagAnchor = regexp.MustCompile(`(?:^|[ \t[(|])(-[A-Za-z])(?:$|[ \t)\]|])`)

func sharedUsageFlags(src, dst string) bool {
	hits := make(map[string]bool)
	for _, m := range shortFlagAnchor.FindAllStringSubmatch(src, -1) {
		hits[m[1]] = true
	}
	n := 0
	for _, m := range shortFlagAnchor.FindAllStringSubmatch(dst, -1) {
		if hits[m[1]] {
			delete(hits, m[1])
			n++
		}
	}
	return n >= 2
}

// A metavar such as <git-dir> and the option --separate-git-dir do not
// introduce another command. Reject multiple actual Git invocations.
var usageCommandRE = regexp.MustCompile(`(?:^|[ \t\n>])git(?:[ \t]+([\pL][\pL\pN_-]*)|[ \t]+|$)`)
var usageIntroRE = regexp.MustCompile(`^git[ \t]+[a-z][a-z0-9-]*(?:[ \t]+[a-z][a-z0-9-]*)?[ \t]+[<(\[-]`)

func usageLiteralFields(form typoForm) []typoField {
	src, dst := form.source, form.target
	if src == dst || !strings.HasPrefix(src, "git ") || !strings.ContainsAny(src, "[(") || !usageIntroRE.MatchString(src) {
		return nil
	}
	left, right := usageCommandRE.FindAllStringSubmatchIndex(src, -1), usageCommandRE.FindAllStringSubmatchIndex(dst, -1)
	if len(left) != 1 || len(right) != 1 || left[0][2] < 0 {
		return nil
	}
	a, b := left[0], right[0]
	command := src[a[2]:a[3]]
	if !gitCommandNames[command] {
		return nil
	}
	sameCommand := b[2] >= 0 && command == dst[b[2]:b[3]]
	var fields []typoField
	if m := configUsageActionRE.FindStringSubmatchIndex(src); m != nil && strings.Contains(dst, "[") {
		// A translated or reordered command can leave just "git" or
		// "git config" ahead of the synopsis groups.
		action := src[m[2]:m[3]]
		if sameCommand {
			next := commandActionRE.FindStringSubmatchIndex(dst[b[3]:])
			if next == nil || dst[b[3]+next[2]:b[3]+next[3]] != action {
				field := typoField{rule: "git config action", source: &typoSpan{m[2], m[3]}, missing: true}
				// The legacy flag immediately after "git config" names the same action.
				options := usageOptions(dst)["--"+action]
				if len(options) == 1 && options[0].span.start >= b[3] && strings.TrimSpace(dst[b[3]:options[0].span.start]) == "" {
					field.target = &options[0].span
					field.missing = false
					field.equivalent = true
				}
				fields = append(fields, field)
			}
		} else if strings.Contains(" "+strings.Join(strings.Fields(dst), " ")+" ", " config git ") {
			fields = append(fields, typoField{rule: "git config command", source: &typoSpan{0, m[3]}, missing: true})
		}
	}
	if !sameCommand {
		// An inverted command at the start of a translated synopsis still
		// identifies the owner of its bracketed options.
		first := strings.IndexByte(dst, '[')
		if first < 0 || !strings.HasSuffix(strings.TrimSpace(dst[:first]), " git") ||
			!strings.Contains(" "+strings.Join(strings.Fields(dst[:first]), " ")+" ", " "+command+" ") &&
				!sharedUsageFlags(src, dst) {
			return fields
		}
	}
	fields = append(fields, optionalArgumentFields(src, dst)...)
	return append(fields, choiceFields(src, dst, command)...)
}

func optionalArgumentFields(src, dst string) []typoField {
	var fields []typoField
	source, target := usageOptions(src), usageOptions(dst)
	for name, options := range source {
		for _, opt := range options {
			if !opt.optional {
				continue
			}
			matches := target[name]
			switch {
			case len(matches) == 0 && !equivalentUsageOption(name, source, target):
				span := opt.span
				fields = append(fields, typoField{rule: "usage option", source: &span, missing: true})
			case len(options) == 1 && len(matches) == 1 && opt.spaced && matches[0].joined:
				fields = append(fields, typoField{rule: "option argument separator", source: &typoSpan{opt.span.end, opt.span.end + 1}, missing: true})
			}
			break
		}
	}
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].source.start < fields[j].source.start })
	return fields
}

func choiceFields(src, dst, command string) []typoField {
	var fields []typoField
	leftChoices, rightChoices := usageChoices(src, command), usageChoices(dst, command)
	if rightChoices != nil {
		words := make(map[string]bool)
		for _, s := range rightChoices {
			words[dst[s.start:s.end]] = true
		}
		for _, s := range leftChoices {
			if !words[src[s.start:s.end]] {
				span := s
				fields = append(fields, typoField{rule: "usage alternative", source: &span, missing: true})
			}
		}
	}
	return fields
}
