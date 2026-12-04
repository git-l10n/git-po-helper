package util

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Regenerate from a local checkout containing the pinned command-list.txt.
//go:generate python3 generate-command-names.py ../../git-po

var commandPathRE = regexp.MustCompile(`\bgit\b(?:[ \t]+([\pL\pN_][\pL\pM\pN_-]*))?`)
var commandActionRE = regexp.MustCompile(`^[ \t]+([\pL\pN_][\pL\pM\pN_-]*)`)
var wrappedCommandWordRE = regexp.MustCompile(`^[ \t]*\r?\n[ \t]*([\pL\pN_][\pL\pM\pN_-]*)`)

// A flag or a usage metavariable can follow the command directly or
// follow a subcommand, as in "git refs exists <ref>".
var commandArgumentRE = regexp.MustCompile(`^[ \t]+(?:[\pL\pN_-]+[ \t]+)?(?:--?[a-zA-Z]|--(?:[ \t]|$)|\[[^][\r\n]+\]|<[\pL\pN_][\pL\pM\pN_.-]*>)`)

// These worktree actions are documented in the usage lines of the template.
var worktreeActions = map[string]bool{
	"add": true, "list": true, "lock": true, "move": true, "prune": true,
	"remove": true, "repair": true, "unlock": true,
}

func knownCommandAction(command, action string) bool {
	switch command {
	case "worktree":
		return worktreeActions[action]
	case "refs":
		return action == "exists"
	case "bisect":
		return action == "start" || action == "reset"
	}
	return false
}

type commandPath struct {
	name, action, commandWord typoSpan
	endsAfterName             bool
}

func commandWordEnd(tail string) bool {
	// Permit a sentence-ending period without accepting a path component.
	tail = strings.TrimPrefix(tail, ".")
	r, _ := utf8.DecodeRuneInString(tail)
	return tail == "" || inlineBoundary(r)
}

func commandOpeningQuote(prefix string) rune {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(prefix, " \t\u00a0\u202f"))
	if strings.ContainsRune("'\"`「『«»“„”‘‚’", r) {
		return r
	}
	return 0
}

func commandEnds(prefix, tail string) bool {
	end := strings.TrimLeft(tail, " \t")
	open := commandOpeningQuote(prefix)
	if end == "" || end[0] == '\n' && open == 0 {
		return true
	}
	// A quoted argument may start here too. Only a delimiter that
	// closes the quote around the whole command proves it ended.
	close, _ := utf8.DecodeRuneInString(strings.TrimLeft(end, "\u00a0\u202f"))
	return commandQuotePair(open, close)
}

func commandQuotePair(open, close rune) bool {
	switch open {
	case '\'', '"', '`', '”', '’':
		return close == open
	case '「':
		return close == '」'
	case '『':
		return close == '』'
	case '«':
		return close == '»'
	case '»':
		return close == '«'
	case '“', '„':
		return close == '”' || open == '„' && close == '“'
	case '‘', '‚':
		return close == '’' || open == '‚' && close == '‘'
	}
	return false
}

func commandContext(prefix, tail string, hasAction, translatedUsage bool) bool {
	line := prefix[strings.LastIndexByte(prefix, '\n')+1:]
	open := commandOpeningQuote(line)
	quoted := open != 0
	if open == '”' || open == '’' {
		// These marks can open Swedish quotations or close a preceding
		// word. Require an opening boundary and its partner on this line.
		before := strings.TrimRight(line, " \t\u00a0\u202f")
		before = before[:len(before)-utf8.RuneLen(open)]
		prev, _ := utf8.DecodeLastRuneInString(before)
		rest := strings.SplitN(tail, "\n", 2)[0]
		quoted = (before == "" || inlineBoundary(prev)) && strings.ContainsRune(rest, open)
	}
	if quoted || hasAction || commandArgumentRE.MatchString(tail) {
		return true
	}
	// A command on a line by itself or after a shell prompt is also
	// unambiguous. A line beginning "git diff header lacks ..." is prose.
	lead := strings.TrimSpace(line)
	end := strings.TrimLeft(tail, " \t")
	// A translated usage line may use bare localized metavariables.
	return lead == "$" || (lead == "" && (translatedUsage || end == "" || end[0] == '\n'))
}

func commandPaths(text string, source bool) ([]typoExample, []commandPath) {
	var examples []typoExample
	var paths []commandPath
	for _, m := range commandPathRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:m[0]])
			if !inlineBoundary(r) {
				continue
			}
		}
		// A localized quotation may wrap between git and its command.
		// Only join lines when a closing quote delimits the argument.
		if m[2] < 0 && commandOpeningQuote(text[:m[0]]) != 0 {
			if word := wrappedCommandWordRE.FindStringSubmatchIndex(text[m[1]:]); word != nil {
				start, end := m[1]+word[2], m[1]+word[3]
				if strings.TrimSpace(text[end:]) != "" && commandEnds(text[:m[0]], text[end:]) {
					m[2], m[3] = start, end
				}
			}
		}
		if m[2] < 0 {
			if !source && commandContext(text[:m[0]], text[m[1]:], false, false) && commandEnds(text[:m[0]], text[m[1]:]) {
				examples = append(examples, typoExample{kind: "git command"})
				paths = append(paths, commandPath{})
			}
			continue
		}
		name := text[m[2]:m[3]]
		tail := text[m[3]:]
		if source && !gitCommandNames[name] || !commandWordEnd(tail) {
			continue
		}
		p := commandPath{name: typoSpan{m[2], m[3]}, commandWord: typoSpan{m[0], m[3]}}
		p.endsAfterName = commandEnds(text[:m[0]], tail)
		ex := typoExample{kind: "git command", tokens: []string{name}, anchors: []string{name}}
		if name == "worktree" || name == "refs" || name == "bisect" {
			if a := commandActionRE.FindStringSubmatchIndex(tail); a != nil && commandWordEnd(tail[a[3]:]) {
				action := tail[a[2]:a[3]]
				if !source || knownCommandAction(name, action) {
					ex.tokens = append(ex.tokens, action)
					p.action = typoSpan{m[3] + a[2], m[3] + a[3]}
				}
			}
		}
		knownAction := p.action.end > 0 && knownCommandAction(name, text[p.action.start:p.action.end])
		if !commandContext(text[:m[0]], tail, knownAction, !source) {
			continue
		}
		examples = append(examples, ex)
		paths = append(paths, p)
	}
	return examples, paths
}

func commandPathFields(form typoForm) []typoField {
	src, from := commandPaths(form.source, true)
	if len(src) == 0 {
		return nil
	}
	dst, to := commandPaths(form.target, false)
	pairs := pairTypoExamples(src, dst)
	// A surviving git prefix can identify the last command after the
	// shared engine has paired exact paths and unique command names.
	if len(src) == len(dst) {
		used := make([]bool, len(dst))
		var unmatched []int
		for i, pair := range pairs {
			if pair.target >= 0 {
				used[pair.target] = true
			} else {
				unmatched = append(unmatched, i)
			}
		}
		if len(unmatched) == 1 {
			for j, paired := range used {
				if !paired {
					pairs[unmatched[0]].target = j
				}
			}
		}
	}
	var fields []typoField
	for i, pair := range pairs {
		if pair.target < 0 {
			continue
		}
		a, b := &from[i], &to[pair.target]
		if b.name.end == 0 {
			fields = append(fields, typoField{rule: "git command", source: &a.name, sourceWord: &a.commandWord, missing: true})
			continue
		}
		// The verified git prefix also explains an entire legacy word such
		// as "git cherry-pick", even when "git am" has no legacy token.
		// Equal command words need no claim over unrelated legacy findings.
		if src[i].tokens[0] != dst[pair.target].tokens[0] {
			fields = append(fields, typoField{rule: "git command", source: &a.name, target: &b.name,
				sourceWord: &a.commandWord, targetWord: &b.commandWord})
		}
		if a.action.end == 0 || src[i].tokens[0] != dst[pair.target].tokens[0] {
			continue
		}
		if b.action.end != 0 {
			if src[i].tokens[1] == dst[pair.target].tokens[1] {
				continue
			}
			fields = append(fields, typoField{rule: "git " + src[i].tokens[0] + " action", source: &a.action, target: &b.action})
		} else if b.endsAfterName {
			fields = append(fields, typoField{rule: "git " + src[i].tokens[0] + " action", source: &a.action, missing: true})
		}
	}
	return fields
}
