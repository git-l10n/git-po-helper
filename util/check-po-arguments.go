package util

import (
	"strconv"

	log "github.com/sirupsen/logrus"
)

type argumentID struct {
	position int
	variable string
}

type formatArguments map[argumentID]string

type argumentIssue struct {
	unsupported string
	reason      string
	position    int
}

// A nil map means malformed syntax unless the parser found an
// unsupported directive. Only malformed translations are errors.
type argumentParsers map[string]func(string) (formatArguments, *argumentIssue)

func formatParsers() argumentParsers {
	return argumentParsers{"c": parseCArguments, "perl": parsePerlArguments, "sh": parseShellArguments}
}

func (p argumentParsers) check(locale string, coverage *FormatCoverage, entries []decodedPoEntry, d pluralDistribution, out *FormatFindings) {
	if len(p) == 0 {
		return
	}
	for _, e := range entries {
		for _, flags := range e.effectiveFlags(coverage) {
			p.checkEntry(locale, e, flags, d, "Go", out)
		}
	}
}

// A matching template can supply its own flags and evidence label while
// the translation retains its original location and message identity.
func (p argumentParsers) checkEntry(locale string, e decodedPoEntry, flags poFlagSet, d pluralDistribution, label string, out *FormatFindings) {
	if e.Obsolete || !e.HasID || flags.fuzzy() || !flags.positive("c-format") && !flags.positive("perl-format") && !flags.positive("sh-format") {
		return
	}
	k := FormatFindingKey{
		Path: e.Path, Revision: e.Revision, Locale: locale, EntryInstance: e.Instance,
		FirstLine: e.FirstLine, LastLine: e.LastLine, Phase: "translation", Rule: "format.argument-mismatch",
		HasContext: e.HasContext, SourceField: "msgid",
	}
	fields := e.Fields
	if len(fields) > 0 && fields[0].Kind == poLineMsgctxt {
		k.Context, fields = fields[0].Value, fields[1:]
	}
	if len(fields) < 2 || fields[0].Kind != poLineMsgid || fields[0].Value == "" {
		return
	}
	k.MsgID, fields = fields[0].Value, fields[1:]
	source := k.MsgID
	if e.HasPlural {
		if len(fields) < 2 || fields[0].Kind != poLineMsgidPlural {
			return
		}
		k.SourceField, k.MsgIDPlural = "msgid_plural", fields[0].Value
		source, fields = k.MsgIDPlural, fields[1:]
		for i, f := range fields {
			if f.Kind != poLineMsgstrN || pluralDecimal(f.Index) != strconv.Itoa(i) {
				return
			}
		}
	} else if len(fields) != 1 || fields[0].Kind != poLineMsgstr {
		return
	}
	if fields[0].Value == "" {
		return
	}
	sources := []string{label}
	if len(flags.versions) == 0 {
		sources = append(sources, "generic policy")
	}
	d = d.restricted(flags.pluralRange(), len(fields))
	for _, family := range []string{"c", "perl", "sh"} {
		parse := p[family]
		if parse == nil || !flags.checkTranslation(family+"-format") {
			continue
		}
		k.Family = family
		report := func(key FormatFindingKey, id argumentID, reason, expected, actual string, level log.Level) {
			key.Argument, key.Variable = id.position, id.variable
			key.Reason, key.Expected, key.Actual = reason, expected, actual
			out.Add(FormatFinding{FormatFindingKey: key, Level: level, Sources: sources, TargetGroups: flags.versions})
		}
		want, issue := parse(source)
		if issue != nil && issue.unsupported != "" {
			report(k, argumentID{}, "unsupported directive in "+k.SourceField, "", issue.unsupported, log.WarnLevel)
			continue
		}
		if want == nil {
			continue
		}
		for i, f := range fields {
			key := k
			key.HasForm, key.Form = e.HasPlural, i
			got, issue := parse(f.Value)
			if issue != nil && issue.unsupported != "" {
				report(key, argumentID{}, "unsupported directive in msgstr", "", issue.unsupported, log.WarnLevel)
				continue
			}
			if got == nil {
				if issue != nil {
					report(key, argumentID{position: issue.position}, issue.reason, "valid format", f.Value, log.ErrorLevel)
					continue
				}
				report(key, argumentID{}, "invalid msgstr", "valid format", f.Value, log.ErrorLevel)
				continue
			}
			strict, known := d.strict(uint64(i), len(fields))
			for id, typ := range want {
				if actual, ok := got[id]; ok {
					if actual != typ {
						report(key, id, "type", typ, actual, log.ErrorLevel)
					}
				} else if strict {
					report(key, id, "missing", typ, "", log.ErrorLevel)
				} else if !known {
					report(key, id, "missing", typ, "", log.WarnLevel)
				}
			}
			for id, typ := range got {
				if _, ok := want[id]; !ok {
					report(key, id, "extra", "", typ, log.ErrorLevel)
				}
			}
		}
	}
}
