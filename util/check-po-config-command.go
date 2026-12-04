package util

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Match the assignment forms with at most one argument-free option. Other
// config actions and options that take a separate argument need their own
// grammar. Keep matches on one command line.
var configCommandRE = regexp.MustCompile(`\bgit[ \t]+config[ \t]+(?:(set)[ \t]+)?(?:(--[a-zA-Z][a-zA-Z0-9-]*)[ \t]+)?([a-zA-Z][a-zA-Z0-9-]*(?:\.[a-zA-Z][a-zA-Z0-9-]*)+)(?:[ \t]+([\pL\pM\pN_-]+)|[ \t]*\z)`)

type configCommand struct {
	key, value, option typoSpan
}

func knownConfigValue(key, value string) bool {
	switch value {
	case "true", "false":
		return key == "pull.rebase" || key == "pull.ff" || key == "fetch.showForcedUpdates" ||
			key == "extensions.submodulePathConfig" || strings.HasPrefix(key, "advice.")
	case "only":
		return key == "pull.ff"
	case "auto":
		return key == "sendemail.confirm"
	case "origin":
		return key == "checkout.defaultRemote"
	default:
		return false
	}
}

func configCommands(text string, source bool) ([]typoExample, []configCommand) {
	var examples []typoExample
	var commands []configCommand
	for _, m := range configCommandRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:m[0]])
			if !inlineBoundary(r) {
				continue
			}
		}
		tail := strings.TrimPrefix(text[m[1]:], ".")
		if tail != "" {
			r, _ := utf8.DecodeRuneInString(tail)
			if !inlineBoundary(r) {
				continue
			}
		}
		key := text[m[6]:m[7]]
		var value string
		if m[8] >= 0 {
			value = text[m[8]:m[9]]
		}
		action := "git config"
		if m[2] >= 0 {
			action += " set"
		}
		var option string
		if m[4] >= 0 {
			option = text[m[4]:m[5]]
		}
		if source {
			switch option {
			case "", "--global", "--local", "--system", "--worktree":
			default:
				continue
			}
		}
		examples = append(examples, typoExample{kind: action,
			tokens: []string{key, value, option}, anchors: []string{key}})
		commands = append(commands, configCommand{typoSpan{m[6], m[7]}, typoSpan{m[8], m[9]}, typoSpan{m[4], m[5]}})
	}
	return examples, commands
}

func configCommandFields(form typoForm) []typoField {
	source, before := configCommands(form.source, true)
	if len(source) == 0 {
		return nil
	}
	target, after := configCommands(form.target, false)
	pairs := pairTypoExamples(source, target)
	// A surviving literal value can also identify a renamed key when the
	// command occurs exactly once on both sides.
	if len(source) == 1 && len(target) == 1 && source[0].kind == target[0].kind &&
		source[0].tokens[1] == target[0].tokens[1] && knownConfigValue(source[0].tokens[0], source[0].tokens[1]) {
		pairs[0].target = 0
	}
	var fields []typoField
	for i, pair := range pairs {
		if pair.target < 0 {
			continue
		}
		a, b := &before[i], &after[pair.target]
		if a.value.start < 0 {
			// A source-side query participates only in example pairing.
			continue
		}
		key, value := source[i].tokens[0], source[i].tokens[1]
		fields = append(fields, typoField{rule: source[i].kind + " key", source: &a.key, target: &b.key})
		if knownConfigValue(key, value) {
			field := typoField{rule: key + " value", source: &a.value}
			if b.value.start >= 0 {
				field.target = &b.value
			} else {
				field.missing = true
			}
			fields = append(fields, field)
		}
		if a.option.start >= 0 && b.option.start >= 0 {
			fields = append(fields, typoField{rule: source[i].kind + " option", source: &a.option, target: &b.option})
		}
	}
	return fields
}
