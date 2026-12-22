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

func pluralCount(line string) string {
	for field := range strings.SplitSeq(line, ";") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(field), "nplurals="); ok {
			return pluralDecimal(value)
		}
	}
	return ""
}

func checkFormatPlurals(locale string, coverage *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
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
			count = pluralCount(value)
			if count == "" || count == "0" {
				var targets []string
				for _, group := range coverage.Groups("header") {
					targets = append(targets, group.Versions...)
				}
				report(key(e), targets, "invalid nplurals", "positive integer", value)
				count = ""
			}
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
			if !present {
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
}
