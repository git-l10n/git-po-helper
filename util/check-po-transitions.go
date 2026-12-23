package util

import (
	"cmp"
	"reflect"
	"slices"
	"strconv"
)

type translationCoverage struct {
	states           [translationUnknown + 1]int
	extra, rewritten int
}

type translationChange struct {
	key                   messageKey
	beforeLine, afterLine int
	rule                  string
	forms                 []int
}

type translationDelta struct {
	before, after                       translationCoverage
	matrix                              [translationUnknown][translationUnknown]int
	added, removed, modified, unchanged int
	lost, newFuzzy, nowSource           int
	findings                            []translationChange
	review                              string
	unavailable                         string
	currentOnly                         bool
}

// Match the decoded source as well as the escaped key in the PO index.
func (c *translationCatalog) matchedState(e GettextEntry, source messageIndex) (translationState, translationEvidence) {
	key := identity(e)
	if c.index.literals[key] != source.literals[key] {
		return translationMissing, translationEvidence{}
	}
	return c.state(e)
}

// Walk both PO catalogs independently of the template. A message removed
// upstream can disappear from the POT before the translator removes it.
func (d *translationDelta) countChanges(base, head *translationCatalog, comparable bool) {
	for _, e := range base.index.entries {
		a, left := base.state(e)
		b, right := head.matchedState(e, base.index)
		switch {
		case a == translationUnknown || b == translationUnknown:
			d.unavailable = cmp.Or(d.unavailable, left.problem, right.problem)
		case a != translationComplete:
			if b == translationComplete {
				d.added++
			}
		case b != translationComplete:
			d.removed++
		case left.plural && !comparable:
			// Coverage is known, but comparing individual forms is unsafe.
			d.unavailable = cmp.Or(d.unavailable, "incomparable plural forms")
		case slices.Equal(left.forms, right.forms):
			d.unchanged++
		default:
			d.modified++
		}
	}
	// A changed context or plural declaration has two distinct identities.
	for _, e := range head.index.entries {
		if a, _ := base.matchedState(e, head.index); a != translationMissing {
			continue
		}
		switch b, right := head.state(e); b {
		case translationComplete:
			d.added++
		case translationUnknown:
			d.unavailable = cmp.Or(d.unavailable, right.problem)
		}
	}
}

func (c *translationCatalog) coverage(template messageIndex) translationCoverage {
	var result translationCoverage
	for _, e := range c.index.entries {
		t, _, ok := template.lookup(identity(e))
		if !ok {
			result.extra++
		} else if t.MsgIDPlural != e.MsgIDPlural {
			result.rewritten++
		}
	}
	return result
}

func comparablePlurals(base, head *translationCatalog) bool {
	return base.distribution.known && head.distribution.known && base.count == head.count && reflect.DeepEqual(base.distribution.expr, head.distribution.expr)
}

func compareTranslations(template messageIndex, base, head *translationCatalog) translationDelta {
	d := translationDelta{after: head.coverage(template), currentOnly: base == nil}
	comparable := false
	if base != nil {
		d.before = base.coverage(template)
		comparable = comparablePlurals(base, head)
		d.countChanges(base, head, comparable)
	}
	for _, t := range template.entries {
		key := identity(t)
		literal, escaped := template.literals[key]
		b, right := head.matchedState(t, template)
		d.after.states[b]++
		if base == nil {
			continue
		}
		a, left := base.matchedState(t, template)
		d.before.states[a]++
		if a != translationUnknown && b != translationUnknown {
			d.matrix[a][b]++
		}
		if a == translationMissing || b == translationMissing {
			continue
		}
		if a == translationUnknown || b == translationUnknown {
			if t.MsgIDPlural != "" {
				d.review = "unverified plural forms"
			}
			continue
		}
		byForm := true
		if t.MsgIDPlural != "" {
			byForm = comparable && base.count == strconv.Itoa(len(left.forms)) && head.count == strconv.Itoa(len(right.forms))
			if !byForm {
				d.review = "changed or unverified plural rules"
			}
		}
		if left.fuzzy || a == translationEmpty {
			continue
		}
		change := translationChange{key: key, beforeLine: left.line, afterLine: right.line}
		if byForm {
			for i, text := range left.forms {
				if text != "" && right.forms[i] == "" {
					change.rule = "translation.lost"
					if left.plural {
						change.forms = append(change.forms, i)
					}
				}
			}
		} else if head.count == strconv.Itoa(len(right.forms)) && !slices.ContainsFunc(right.forms, func(s string) bool { return s != "" }) {
			change.rule = "translation.lost"
		}
		if change.rule == "" && a == translationComplete {
			switch {
			case b == translationFuzzy:
				change.rule = "translation.new-fuzzy"
			case b == translationComplete && byForm:
				if !escaped {
					literal = literalSource{id: poUnescape(t.MsgID), plural: poUnescape(t.MsgIDPlural)}
				}
				change.checkSource(literal, head.distribution, left, right)
			}
		}
		if change.rule != "" {
			d.findings = append(d.findings, change)
			switch change.rule {
			case "translation.lost":
				d.lost++
			case "translation.new-fuzzy":
				d.newFuzzy++
			case "translation.now-source":
				d.nowSource++
			}
		}
	}
	return d
}

// Only compare source text when the sampled plural mapping identifies
// a single spelling. Forms shared by n=1 and other counts are ambiguous.
func (change *translationChange) checkSource(source literalSource, dist pluralDistribution, left, right translationEvidence) {
	var one uint64
	if right.plural {
		var err error
		one, err = dist.expr.eval(1, 64)
		if err != nil {
			return
		}
	}
	for i, value := range right.forms {
		text := source.id
		if right.plural {
			form := uint64(i)
			if dist.hits[form] == 0 || form == one && dist.hits[form] != 1 {
				continue
			}
			if form != one {
				text = source.plural
			}
		}
		if value == text && left.forms[i] != text && !technicalSource(text) {
			change.rule = "translation.now-source"
			if right.plural {
				change.forms = append(change.forms, i)
			}
		}
	}
}

func technicalSource(s string) bool {
	switch s {
	case "Git", "git", "HEAD", "FETCH_HEAD", "ORIG_HEAD", "MERGE_HEAD", "SHA-1", "SHA-256", "UTF-8", "GPG", "HTTP", "HTTPS", "SSH":
		return true
	}
	return false
}
