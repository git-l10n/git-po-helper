package util

import (
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

func checkFormatNewlines(locale string, coverage *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
	for _, e := range entries {
		if !e.Obsolete && e.HasID {
			e.checkNewlines(locale, coverage, out)
		}
	}
}

func (e decodedPoEntry) checkNewlines(locale string, coverage *FormatCoverage, out *FormatFindings) {
	k := FormatFindingKey{
		Path: e.Path, Revision: e.Revision, Locale: locale, EntryInstance: e.Instance,
		FirstLine: e.FirstLine, LastLine: e.LastLine, Phase: "translation",
		Rule: "format.newline", HasContext: e.HasContext,
	}
	fields := e.Fields
	if len(fields) > 0 && fields[0].Kind == poLineMsgctxt {
		k.Context, fields = fields[0].Value, fields[1:]
	}
	if len(fields) < 2 || fields[0].Kind != poLineMsgid || fields[0].Value == "" {
		return
	}
	k.MsgID, fields = fields[0].Value, fields[1:]
	if e.HasPlural {
		if len(fields) < 2 || fields[0].Kind != poLineMsgidPlural {
			return
		}
		k.MsgIDPlural, fields = fields[0].Value, fields[1:]
		first, err := strconv.ParseUint(strings.TrimSpace(fields[0].Index), 10, 63)
		if fields[0].Kind != poLineMsgstrN || err != nil || first != 0 {
			return
		}
	} else if fields[0].Kind != poLineMsgstr {
		return
	}
	// msgfmt skips the entire message only when its first form is empty.
	if fields[0].Value == "" {
		return
	}
	var sets []poFlagSet
	compare := func(name, value string) {
		report := func(reason string, expected bool) {
			if sets == nil {
				sets = e.effectiveFlags(coverage)
			}
			k.Reason = reason
			k.Expected, k.Actual = "msgid without newline", name+" with newline"
			if expected {
				k.Expected, k.Actual = "msgid with newline", name+" without newline"
			}
			for _, flags := range sets {
				if !flags.fuzzy() {
					out.Add(FormatFinding{FormatFindingKey: k, Level: log.ErrorLevel, Sources: []string{"Go"}, TargetGroups: flags.versions})
				}
			}
		}
		if begin := strings.HasPrefix(k.MsgID, "\n"); begin != strings.HasPrefix(value, "\n") {
			report("begin", begin)
		}
		if end := strings.HasSuffix(k.MsgID, "\n"); end != strings.HasSuffix(value, "\n") {
			report("end", end)
		}
	}
	if !e.HasPlural {
		compare("msgstr", fields[0].Value)
		return
	}
	k.SourceField = "msgid_plural"
	compare(k.SourceField, k.MsgIDPlural)
	k.SourceField, k.HasForm = "", true
	for _, f := range fields {
		n, err := strconv.ParseUint(strings.TrimSpace(f.Index), 10, 63)
		if f.Kind == poLineMsgstrN && err == nil {
			k.Form = int(n)
			compare("msgstr", f.Value)
		}
	}
}
