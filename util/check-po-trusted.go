package util

import (
	"strings"

	log "github.com/sirupsen/logrus"
)

// Trusted policy compares declarations across both comment syntaxes,
// independently of which ones the installed msgfmt understands.
type trustedDeclarations map[string]bool

func (d trustedDeclarations) add(line string) {
	line = strings.TrimSpace(strings.ReplaceAll(line, "\\\n", ""))
	if !strings.HasPrefix(line, "#,") && !strings.HasPrefix(line, "#=") {
		return
	}
	for _, flag := range strings.Fields(strings.ReplaceAll(line[2:], ",", " ")) {
		if strings.HasSuffix(flag, "-format") && knownPoFlag(flag) {
			d[flag] = true
		}
	}
}

func (d trustedDeclarations) names(family string) string {
	var names []string
	for _, prefix := range []string{"", "no-", "possible-"} {
		if name := prefix + family; d[name] {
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
func compareTrustedFlags(locale string, source *GettextEntry, e decodedPoEntry, out *FormatFindings) {
	if e.Obsolete || !e.HasID {
		return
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
		return
	}
	for _, family := range []string{"c", "perl", "sh"} {
		name := family + "-format"
		level := log.ErrorLevel
		switch {
		case got["no-"+name] && (got[name] || got["possible-"+name]):
			key.Reason = "conflict"
		case source == nil:
			continue
		case want[name] != got[name] || want["no-"+name] != got["no-"+name]:
			key.Reason = "mismatch"
		case want["possible-"+name] != got["possible-"+name]:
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
}
