package util

import (
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Keep decimal declarations as text. Neither a count nor a subscript
// supplied by the catalog may determine an allocation or loop bound.
func pluralDecimal(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.Trim(value, "0123456789") != "" {
		return ""
	}
	if digits := strings.TrimLeft(value, "0"); digits != "" {
		return digits
	}
	return "0"
}

func pluralField(line, prefix string) string {
	for field := range strings.SplitSeq(line, ";") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(field), prefix); ok {
			return value
		}
	}
	return ""
}

func checkFormatPlurals(locale string, coverage *FormatCoverage, entries []decodedPoEntry, out *FormatFindings, headerKnown bool) pluralDistribution {
	var distribution pluralDistribution
	key := func(e decodedPoEntry) FormatFindingKey {
		return FormatFindingKey{
			Path: e.Path, Revision: e.Revision, Locale: locale, EntryInstance: e.Instance,
			FirstLine: e.FirstLine, LastLine: e.LastLine, Phase: "translation", Rule: "format.plural",
		}
	}
	report := func(k FormatFindingKey, targets []string, reason, expected, actual string) {
		k.Reason, k.Expected, k.Actual = reason, expected, actual
		out.Add(FormatFinding{FormatFindingKey: k, Level: log.ErrorLevel, Sources: []string{"Go"}, TargetGroups: targets})
	}
	var count string
	present := false
	for _, e := range entries {
		for _, line := range e.Header {
			name, value, ok := strings.Cut(line, ":")
			if !ok || !strings.EqualFold(name, "Plural-Forms") {
				continue
			}
			present = true
			// Git v2.56.0 bg.po repeats the label. All measured msgfmt
			// versions still use the count and formula that follow it.
			fields := strings.TrimPrefix(strings.TrimSpace(value), "Plural-Forms:")
			count = pluralDecimal(pluralField(fields, "nplurals="))
			var targets []string
			for _, group := range coverage.Groups("header") {
				targets = append(targets, group.Versions...)
			}
			if count == "" || count == "0" {
				report(key(e), targets, "invalid nplurals", "positive integer", value)
				count = ""
			}
			distribution = checkPluralFormula(pluralField(fields, "plural="), count, key(e), targets, out)
			break
		}
		if present {
			break
		}
	}

	var missing FormatFindingKey
	for _, e := range entries {
		if e.Obsolete || !e.HasPlural {
			continue
		}
		k, fields := key(e), e.Fields
		if len(fields) > 0 && fields[0].Kind == poLineMsgctxt {
			k.HasContext, k.Context, fields = true, fields[0].Value, fields[1:]
		}
		if len(fields) < 2 || fields[0].Kind != poLineMsgid || fields[1].Kind != poLineMsgidPlural {
			continue
		}
		k.MsgID, k.MsgIDPlural, fields = fields[0].Value, fields[1].Value, fields[2:]
		for _, flags := range e.effectiveFlags(coverage) {
			if len(fields) == 0 || fields[0].Kind != poLineMsgstrN {
				report(k, flags.versions, "missing form", "msgstr[0]", "absent")
				continue
			}
			for i, field := range fields {
				want := strconv.Itoa(i)
				if field.Kind != poLineMsgstrN || pluralDecimal(field.Index) != want {
					report(k, flags.versions, "invalid form index", want, field.Index)
					break
				}
			}
			if flags.fuzzy() || fields[0].Value == "" {
				continue
			}
			distribution.active = true
			if headerKnown && !present {
				// Attribute the single catalog diagnostic to its first active entry.
				if missing.Rule == "" {
					missing = k
				}
				report(missing, flags.versions, "missing Plural-Forms", "Plural-Forms", "absent")
			}
			if count != "" && count != strconv.Itoa(len(fields)) {
				report(k, flags.versions, "form count", count, strconv.Itoa(len(fields)))
			}
		}
	}
	return distribution
}

const pluralSampleMax = 1000

// Only successful samples create keys, so even a sparse catalog needs
// at most pluralSampleMax+1 counters. Retain the tree for range checks.
type pluralDistribution struct {
	expr    *pluralExpr
	hits    map[uint64]int
	known   bool
	active  bool // at least one translated, non-fuzzy plural entry
	limited map[uint64]int
}

func (d pluralDistribution) strict(form uint64, forms int) (strict, known bool) {
	if forms == 1 {
		return true, true
	}
	return d.known && d.hits[form] >= 5 && (d.limited == nil || d.limited[form] > 1), d.known
}

// restricted returns an entry-local view. The catalog distribution is
// shared, but the PO and trusted template may specify different ranges.
func (d pluralDistribution) restricted(r pluralRange, forms int) pluralDistribution {
	d.limited = nil
	if !d.known || forms <= 1 || !r.valid || r.low > r.high {
		return d
	}
	hits := make(map[uint64]int)
	// Count offsets so even a range ending at MaxUint64 terminates.
	last := min(r.high-r.low, uint64(pluralSampleMax))
	for offset := uint64(0); offset <= last; offset++ {
		n := r.low + offset
		a, ea := d.expr.eval(n, 32)
		b, eb := d.expr.eval(n, 64)
		if ea != nil || eb != nil || a != b || a >= uint64(forms) {
			d.known = false
			return d
		}
		hits[a]++
	}
	d.limited = hits
	return d
}

func checkPluralFormula(formula, count string, key FormatFindingKey, targets []string, out *FormatFindings) pluralDistribution {
	// Keep one witness per problem. A width-dependent result or exhausted
	// budget at one n says nothing about failures at other sample points.
	seen := make(map[string]bool)
	report := func(level log.Level, reason, actual string) {
		seen[reason] = true
		key.Reason, key.Actual = reason, actual
		out.Add(FormatFinding{FormatFindingKey: key, Level: level, Sources: []string{"Go"}, TargetGroups: targets})
	}
	expr, err := parsePlural(formula)
	if err != nil {
		level := log.WarnLevel
		if err == errPluralSyntax {
			level = log.ErrorLevel
		}
		report(level, err.Error(), "Plural-Forms")
		return pluralDistribution{}
	}
	// A declaration larger than uint64 covers every representable result.
	limit, countErr := strconv.ParseUint(count, 10, 64)
	d := pluralDistribution{expr: expr, hits: make(map[uint64]int), known: count != ""}
	for n := uint64(0); n <= pluralSampleMax; n++ {
		a, ea := expr.eval(n, 32)
		b, eb := expr.eval(n, 64)
		var reason string
		level := log.WarnLevel
		switch {
		case ea == errPluralLimit || eb == errPluralLimit:
			reason = errPluralLimit.Error()
		case ea == errPluralZero && eb == errPluralZero:
			level, reason = log.ErrorLevel, errPluralZero.Error()
		case ea != nil && ea == eb:
			reason = ea.Error()
		case countErr == nil && (ea == errPluralZero || a >= limit) && (eb == errPluralZero || b >= limit):
			level, reason = log.ErrorLevel, "plural result outside declared range"
			if ea != eb {
				reason = "plural expression fails on both word sizes"
			}
		case ea != eb || a != b:
			reason = "plural result depends on word size"
		default:
			d.hits[a]++
			continue
		}
		d.known = false
		if !seen[reason] {
			report(level, reason, "n="+strconv.FormatUint(n, 10))
		}
	}
	return d
}
