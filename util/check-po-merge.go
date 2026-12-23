package util

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
	log "github.com/sirupsen/logrus"
)

var nativePluralRange = regexp.MustCompile(`^([1-9][0-9]*): nplurals = ([1-9][0-9]*) but plural expression can produce values as large as ([1-9][0-9]*)$`)

// mergeGit joins one original catalog's policy evidence before reportFormats.
// Keep unrecognized diagnostics in their original order, including warnings.
func (a *poAssessment) mergeGit(path, revision string, data []byte, entries []decodedPoEntry, issues []headerIssue) {
	a.status = a.status.Merge(a.native.status)
	out := FormatFindings{coverage: a.findings.coverage}
	raw := make(map[int][]FormatFindingKey)
	plurals := make(map[string][]FormatFindingKey)
	byInstance := make(map[int]*decodedPoEntry)
	matches := make(map[string][]FormatFindingKey)
	bind := func(text string, k FormatFindingKey) {
		matches[text] = append(matches[text], k)
	}
	var first, second *decodedPoEntry
	for i := range entries {
		e := &entries[i]
		byInstance[e.Instance] = e
		if e.Header != nil && e.Path == path && e.Revision == revision {
			if first == nil {
				first = e
			} else {
				second = e
			}
		}
	}
	var duplicate FormatFindingKey
	var original string
	for _, issue := range issues {
		k := FormatFindingKey{Path: path, Revision: revision, Phase: "policy", Rule: issue.rule,
			Reason: issue.message, SourceField: issue.field, FirstLine: issue.first, LastLine: issue.last}
		switch issue.rule {
		case "header.placeholder":
			if first != nil && second == nil {
				bind(fmt.Sprintf("%d: warning: header field '%s' still has the initial default value", first.Fields[1].FirstLine, issue.field), k)
			}
		case "header.structure":
			if second != nil && len(projectHeaders(entries)) == 2 {
				k.FirstLine, k.LastLine = second.Fields[0].FirstLine, second.LastLine
				duplicate = k
				bind(fmt.Sprintf("%d: duplicate message definition...", k.FirstLine), k)
				original = fmt.Sprintf("%s:%d: ...this is the location of the first definition", a.native.input, first.Fields[1].FirstLine)
			}
		case "encoding.raw":
			raw[issue.first] = append(raw[issue.first], k)
		}
		out.Add(FormatFinding{FormatFindingKey: k, Level: issue.level, Sources: []string{"Git"}})
		a.status = a.status.Merge(issue.status())
	}
	if len(raw) > 0 {
		number := 0
		for line := range bytes.Lines(data) {
			number++
			if keys := raw[number]; len(keys) == 1 {
				col := nativeInvalidColumn(line, keys[0].Reason)
				if col == 0 {
					continue
				}
				for _, reason := range []string{"invalid multibyte sequence", "incomplete multibyte sequence at end of line"} {
					bind(fmt.Sprintf("%d:%d: %s", number, col, reason), keys[0])
				}
			}
		}
	}
	for _, f := range a.findings.items {
		e := byInstance[f.EntryInstance]
		if e != nil && e.Path == path && e.Revision == revision && f.Path == path && f.Revision == revision &&
			e.FirstLine == f.FirstLine && e.LastLine == f.LastLine && f.Phase == "translation" {
			switch {
			case f.Rule == "format.header" && f.Reason == "duplicate header" && e == second && duplicate.Rule != "":
				f.FormatFindingKey = duplicate
			case f.Rule == "format.header" && f.Reason == "charset mismatch" && f.Expected == "UTF-8":
				for _, line := range e.Lines {
					if line.Kind >= poLineComment && line.Kind <= poLineObsoletePrev {
						continue
					}
					if invalidLiteralBytes(line.Raw, "UTF-8") {
						if keys := raw[line.FirstLine]; len(keys) == 1 && line.FirstLine == line.LastLine {
							f.FormatFindingKey = keys[0]
						}
						break
					}
				}
			case f.Rule == "format.plural" && f.Reason == "plural result outside declared range" && e == first && second == nil && e.Evidence != nil:
				if fields := e.Evidence.lookup("Plural-Forms"); len(fields) == 1 {
					value := strings.TrimPrefix(strings.TrimSpace(fields[0].value), "Plural-Forms:")
					key := fmt.Sprintf("%d:%s", e.Fields[1].FirstLine, pluralDecimal(pluralField(value, "nplurals=")))
					plurals[key] = append(plurals[key], f.FormatFindingKey)
				}
			}
		}
		out.Add(f)
	}
	a.findings = out
	a.mergeNative(matches, plurals, duplicate, original)
}

// checkGitUTF8 reports the first invalid byte per physical line. msgfmt
// counts display cells, with tab stops every eight columns.
func nativeInvalidColumn(line []byte, reason string) int {
	var width runewidth.Condition
	cells := 0
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRune(line[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			if reason == fmt.Sprintf("invalid UTF-8 at byte column %d", i+1) {
				return cells + 1
			}
			return 0
		case r == '\t':
			cells += 8 - cells%8
		default:
			cells += width.RuneWidth(r)
		}
		i += size
	}
	return 0
}

func (a *poAssessment) mergeNative(matches, plurals map[string][]FormatFindingKey, duplicate FormatFindingKey, original string) {
	var kept []msgfmtLine
	for i := 0; i < len(a.native.lines); i++ {
		line := a.native.lines[i]
		body, ok := strings.CutPrefix(line.text, a.native.input+":")
		if ok && a.native.input != "" && line.kind == msgfmtDiagnostic {
			keys := matches[body]
			if len(keys) == 1 && keys[0].Rule == "header.placeholder" {
				a.findings.Add(FormatFinding{FormatFindingKey: keys[0], Level: log.WarnLevel,
					Sources: []string{"native"}, NativeDetails: []string{line.text}})
				continue
			}
			if m := nativePluralRange.FindStringSubmatch(body); m != nil && (len(m[3]) > len(m[2]) || len(m[3]) == len(m[2]) && m[3] >= m[2]) {
				keys = plurals[m[1]+":"+m[2]]
			}
			if len(keys) == 1 && a.native.status == CheckFailed {
				if keys[0] == duplicate && i+1 < len(a.native.lines) && a.native.lines[i+1].text == original {
					line.text += "\n" + original
					i++
				}
				a.findings.Add(FormatFinding{FormatFindingKey: keys[0], Level: log.ErrorLevel,
					Sources: []string{"native"}, NativeDetails: []string{line.text}})
				continue
			}
		}
		line.text = diagnosticLine(line.text)
		kept = append(kept, line)
	}
	a.native.lines = kept
}
