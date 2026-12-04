package util

import (
	"regexp"
	"strings"
)

// Only compare complete, single-command synopses. Bracketed options may be
// localized. Angle-bracketed metavars may contain several words, and some
// locales use unbracketed uppercase names.
const synopsisSlot = `(?:<` + shortMetavarWord + `(?:[ \t]+` + shortMetavarWord + `)*>|[\p{Lu}][\p{Lu}\p{M}\p{N}_-]*)`
const synopsisGroups = `(?:[ \t]+\[[^\[\]\r\n]+\])*`

var rangeSynopsis = regexp.MustCompile(`^[ \t]*git[ \t]+range-diff` + synopsisGroups +
	`[ \t]+` + synopsisSlot + `([.]+|…)` + synopsisSlot + `[ \t]*$`)

var repeatSynopsis = regexp.MustCompile(`^[ \t]*git[ \t]+([a-z][a-z-]*)` + synopsisGroups +
	`[ \t]+(?:(` + synopsisSlot + `)[ \t]+)?(` + synopsisSlot + `)(?:\.\.\.|…)[ \t]*$`)

// In a two-command pipeline the separator is shell syntax. Restrict the
// operands to simple options and synopsis groups to exclude quoted strings,
// nested alternatives and shell expansions that can contain a literal pipe.
const pipelineArgs = `(?:[ \t]+(?:--?[a-zA-Z0-9-]+(?:=[a-zA-Z0-9-]+)?|\[[^\[\]\r\n|;&]+\]))*`

var pipelineSynopsis = regexp.MustCompile(`^[ \t]*git[ \t]+([a-z][a-z-]*)` + pipelineArgs +
	`[ \t]*(\|\||&&|[|;&])?[ \t]*\bgit[ \t]+([a-z][a-z-]*)` + pipelineArgs + `[ \t]*$`)

func synopsisFields(form typoForm) []typoField {
	src, dst := form.source, form.target
	if !strings.HasPrefix(strings.TrimLeft(src, " \t"), "git") || src == dst {
		return nil
	}
	if a := rangeSynopsis.FindStringSubmatchIndex(src); a != nil && src[a[2]:a[3]] == "..." {
		if b := rangeSynopsis.FindStringSubmatchIndex(dst); b != nil {
			return []typoField{{rule: "revision range separator", source: &typoSpan{a[2], a[3]}, target: &typoSpan{b[2], b[3]}}}
		}
	}
	if a := repeatSynopsis.FindStringSubmatchIndex(src); a != nil && a[4] >= 0 &&
		src[a[4]:a[5]] == src[a[6]:a[7]] && gitCommandNames[src[a[2]:a[3]]] {
		if b := repeatSynopsis.FindStringSubmatchIndex(dst); b != nil && b[4] < 0 && src[a[2]:a[3]] == dst[b[2]:b[3]] {
			return []typoField{{rule: "required command operand", source: &typoSpan{a[4], a[5]}, missing: true}}
		}
	}
	if a := pipelineSynopsis.FindStringSubmatchIndex(src); a != nil && a[4] >= 0 && src[a[4]:a[5]] == "|" {
		left, right := src[a[2]:a[3]], src[a[6]:a[7]]
		if b := pipelineSynopsis.FindStringSubmatchIndex(dst); b != nil && gitCommandNames[left] && gitCommandNames[right] &&
			left == dst[b[2]:b[3]] && right == dst[b[6]:b[7]] {
			field := typoField{rule: "shell pipe", source: &typoSpan{a[4], a[5]}, missing: b[4] < 0}
			if !field.missing {
				field.target = &typoSpan{b[4], b[5]}
			}
			return []typoField{field}
		}
	}
	return nil
}
