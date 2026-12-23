package util

import (
	"strings"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

// gettext starts decoding subsequent literals after the header. Leave
// missing metadata to native warnings and double escapes to checkPoMetaEscapeChars.
func checkFormatHeader(locale string, coverage *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
	var targets []string
	for _, group := range coverage.Groups("header") {
		targets = append(targets, group.Versions...)
	}
	report := func(e decodedPoEntry, reason, expected, actual string) {
		out.Add(FormatFinding{FormatFindingKey: FormatFindingKey{
			Path: e.Path, Revision: e.Revision, Locale: locale, EntryInstance: e.Instance,
			FirstLine: e.FirstLine, LastLine: e.LastLine, Phase: "translation",
			Rule: "format.header", Reason: reason, Expected: expected, Actual: actual,
		}, Level: log.ErrorLevel, Sources: []string{"Go"}, TargetGroups: targets})
	}
	seen := false
	var charset string
	for _, e := range entries {
		if e.Obsolete {
			continue
		}
		if e.Header != nil {
			if seen {
				report(e, "duplicate header", "one header", "another header")
				charset = ""
				continue
			}
			seen = true
			for _, line := range e.Header {
				// gettext looks for the first charset= anywhere in the header.
				if _, name, ok := strings.Cut(line, "charset="); ok {
					if end := strings.IndexAny(name, " \t"); end >= 0 {
						name = name[:end]
					}
					charset = strings.ToUpper(name)
					break
				}
			}
			continue
		}
		if charset != "UTF-8" && charset != "ASCII" {
			continue
		}
		for _, line := range e.Lines {
			if line.Kind >= poLineComment && line.Kind <= poLineObsoletePrev {
				continue
			}
			// Check source bytes before PO numeric escapes are expanded.
			if invalidLiteralBytes(line.Raw, charset) {
				report(e, "charset mismatch", charset, "invalid byte sequence")
				break
			}
		}
	}
}

func invalidLiteralBytes(raw, charset string) bool {
	valid := func(s string) bool {
		if charset == "UTF-8" {
			return utf8.ValidString(s)
		}
		return strings.IndexFunc(s, func(r rune) bool { return r >= utf8.RuneSelf }) < 0
	}
	if valid(raw) {
		return false
	}
	// Exclude trailing comments even when they contain quotes.
	raw = strings.ReplaceAll(raw, "\\\n", "")
	for {
		i := strings.IndexAny(raw, "\"#")
		if i < 0 || raw[i] == '#' {
			return false
		}
		_, rest, ok := decodePoLiteral(raw[i:], nil)
		if !ok {
			return false
		}
		if !valid(raw[i : len(raw)-len(rest)]) {
			return true
		}
		raw = rest
	}
}
