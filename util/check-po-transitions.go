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
	before, after       translationCoverage
	matrix              [translationUnknown][translationUnknown]int
	completed, modified int
	findings            []translationChange
	review              string
	unavailable         string
	currentOnly         bool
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

func compareTranslations(template messageIndex, base, head *translationCatalog) translationDelta {
	d := translationDelta{after: head.coverage(template), currentOnly: base == nil}
	comparable := false
	if base != nil {
		d.before = base.coverage(template)
		comparable = base.distribution.known && head.distribution.known && base.count == head.count && reflect.DeepEqual(base.distribution.expr, head.distribution.expr)
	}
	for _, t := range template.entries {
		b, right := head.state(t)
		d.after.states[b]++
		if base == nil {
			continue
		}
		a, left := base.state(t)
		d.before.states[a]++
		if a != translationUnknown && b != translationUnknown {
			d.matrix[a][b]++
		}
		if a == translationMissing || b == translationMissing {
			continue
		}
		if a == translationUnknown || b == translationUnknown {
			if d.unavailable == "" {
				d.unavailable = cmp.Or(left.problem, right.problem)
			}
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
		if b == translationComplete {
			if a != translationComplete {
				d.completed++
			} else if byForm && !slices.Equal(left.forms, right.forms) {
				d.modified++
			}
		}
		if left.fuzzy || a == translationEmpty {
			continue
		}
		change := translationChange{key: identity(t), beforeLine: left.line, afterLine: right.line}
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
				for i, value := range right.forms {
					source := t.MsgID
					if right.plural {
						// Only a form used exclusively for n=1 has a clear singular source.
						one, err := head.distribution.expr.eval(1, 64)
						if err != nil {
							continue
						}
						if head.distribution.hits[uint64(i)] == 0 {
							continue
						}
						if one != uint64(i) {
							source = t.MsgIDPlural
						} else if head.distribution.hits[one] != 1 {
							continue
						}
					}
					if value == source && left.forms[i] != source && !technicalSource(source) {
						change.rule = "translation.now-source"
						if right.plural {
							change.forms = append(change.forms, i)
						}
					}
				}
			}
		}
		if change.rule != "" {
			d.findings = append(d.findings, change)
		}
	}
	return d
}

func technicalSource(s string) bool {
	switch s {
	case "Git", "git", "HEAD", "FETCH_HEAD", "ORIG_HEAD", "MERGE_HEAD", "SHA-1", "SHA-256", "UTF-8", "GPG", "HTTP", "HTTPS", "SSH":
		return true
	}
	return false
}
