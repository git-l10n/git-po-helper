package util

import (
	"strings"

	log "github.com/sirupsen/logrus"
)

// Trusted policy compares declarations across both comment syntaxes,
// independently of which ones the installed msgfmt understands.
type trustedDeclarations map[string][]rawPoLine

func (d trustedDeclarations) add(line string) {
	line = strings.TrimSpace(strings.ReplaceAll(line, "\\\n", ""))
	if !strings.HasPrefix(line, "#,") && !strings.HasPrefix(line, "#=") {
		return
	}
	for token := range strings.SplitSeq(line[2:], ",") {
		if flag := strings.TrimSpace(token); strings.HasPrefix(flag, "range:") {
			d[flag] = append(d[flag], rawPoLine{Raw: line})
		}
	}
	for _, flag := range strings.Fields(strings.ReplaceAll(line[2:], ",", " ")) {
		if strings.HasSuffix(flag, "-format") && knownPoFlag(flag) {
			d[flag] = append(d[flag], rawPoLine{Raw: line})
		}
	}
}

func (d trustedDeclarations) names(family string) string {
	var names []string
	for _, prefix := range []string{"", "no-", "possible-"} {
		if name := prefix + family; d[name] != nil {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "absent"
	}
	return strings.Join(names, ", ")
}

func declarationKey(locale string, e decodedPoEntry) FormatFindingKey {
	key := FormatFindingKey{
		Path: e.Path, Revision: e.Revision, Locale: locale, EntryInstance: e.Instance,
		FirstLine: e.FirstLine, LastLine: e.LastLine, Phase: "declaration", Rule: "format.flags",
		HasContext: e.HasContext,
	}
	for _, field := range e.Fields {
		switch field.Kind {
		case poLineMsgctxt:
			key.Context = field.Value
		case poLineMsgid:
			key.MsgID = field.Value
		case poLineMsgidPlural:
			key.MsgIDPlural = field.Value
		}
	}
	return key
}

// A snapshot has already rejected contradictory template declarations.
// Only compare entries with the same source and explicit context identity.
func (s *templateSnapshot) trustedMatch(e decodedPoEntry) (GettextEntry, bool) {
	if e.Obsolete || !e.HasID {
		return GettextEntry{}, false
	}
	k := declarationKey("", e)
	source, _, found := s.messages.lookup(messageKey{hasContext: k.HasContext, context: k.Context, id: k.MsgID})
	return source, found && e.HasPlural == (source.MsgIDPlural != "") && k.MsgIDPlural == source.MsgIDPlural
}

// With no template, report only conflicting PO declarations.
func compareTrustedFlags(locale string, source *GettextEntry, e decodedPoEntry, out *FormatFindings) trustedDeclarations {
	if e.Obsolete || !e.HasID {
		return nil
	}
	want, got := trustedDeclarations{}, trustedDeclarations{}
	if source != nil {
		for _, comment := range source.Comments {
			want.add(comment)
		}
	}
	for _, line := range e.Lines {
		if line.Kind == poLineFlagHashComma || line.Kind == poLineFlagHashEq {
			got.add(line.Raw)
		}
	}
	key := declarationKey(locale, e)
	if !key.HasContext && key.MsgID == "" {
		return nil
	}
	differs := func(name string) bool { return (want[name] != nil) != (got[name] != nil) }
	for _, family := range []string{"c", "perl", "sh"} {
		name := family + "-format"
		level := log.ErrorLevel
		switch {
		case (poFlagSet{lines: got}).conflict(name):
			// Generic checks report the PO conflict even without a match.
			if source != nil {
				continue
			}
			key.Reason = "conflict"
		case source == nil:
			continue
		case differs(name) || differs("no-"+name):
			key.Reason = "mismatch"
		case differs("possible-" + name):
			key.Reason, level = "possible mismatch", log.WarnLevel
		default:
			continue
		}
		key.Family, key.Expected, key.Actual = family, want.names(name), got.names(name)
		label := "Git POT"
		if key.Reason == "conflict" {
			key.Expected, label = "consistent declarations", "Go"
		}
		out.Add(FormatFinding{FormatFindingKey: key, Level: level, Sources: []string{label}})
	}
	return want
}

// checkTrusted uses the exact source confirmed by trustedMatch. Only fuzzy
// comes from the PO. All active groups share the same template constraints,
// including an unrestricted distribution when the POT omits range.
func (s *templateSnapshot) checkTrusted(locale string, coverage *FormatCoverage, entries []decodedPoEntry, d pluralDistribution, out *FormatFindings) {
	if s == nil || coverage == nil {
		return
	}
	parsers := formatParsers()
	for _, e := range entries {
		if e.DecodeErr != nil {
			continue
		}
		source, ok := s.trustedMatch(e)
		if !ok {
			continue
		}
		flags := poFlagSet{lines: compareTrustedFlags(locale, &source, e, out)}
		if !flags.positive("c-format") && !flags.positive("perl-format") && !flags.positive("sh-format") {
			continue
		}
		active := false
		for _, po := range e.effectiveFlags(coverage) {
			if !po.fuzzy() {
				active = true
				flags.versions = append(flags.versions, po.versions...)
			}
		}
		if active {
			parsers.checkEntry(locale, e, flags, d, "Git POT", out)
		}
	}
}
