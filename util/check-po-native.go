package util

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

// The native message omits the family. Reject mixed declarations,
// including families outside the Go checker's vocabulary.
func (e rawPoEntry) onlyFamily(family string) bool {
	found := false
	for _, l := range e.Lines {
		if l.Kind != poLineFlagHashComma && l.Kind != poLineFlagHashEq {
			continue
		}
		raw := strings.TrimSpace(strings.ReplaceAll(l.Raw, "\\\n", ""))
		for flag := range strings.SplitSeq(raw[2:], ",") {
			name := strings.TrimPrefix(strings.TrimSpace(flag), "possible-")
			if strings.HasSuffix(name, "-format") {
				if name != family+"-format" {
					return false
				}
				found = true
			}
		}
	}
	return found
}

// Compare complete C-locale messages, including the source declaration
// and translation index. Counts alone cannot identify an argument.
func (k FormatFindingKey) nativeText(e rawPoEntry, text string) bool {
	if k.Phase != "translation" || k.HasForm && !e.HasPlural || k.Form < 0 {
		return false
	}
	target := "msgstr"
	if e.HasPlural && !k.HasForm {
		if k.Rule != "format.newline" || k.SourceField != "msgid_plural" {
			return false
		}
		target = "msgid_plural"
	} else if k.HasForm {
		target += fmt.Sprintf("[%d]", k.Form)
	}
	switch k.Rule {
	case "format.newline":
		if k.Reason != "begin" && k.Reason != "end" {
			return false
		}
		for _, quote := range []string{"'", "\x60"} {
			if text == fmt.Sprintf("%smsgid' and %s%s' entries do not both %s with '\\n'", quote, quote, target, k.Reason) {
				return true
			}
		}
	case "format.argument-mismatch":
		if !e.onlyFamily(k.Family) {
			return false
		}
		if k.Reason == "missing" && k.Family == "sh" && k.Variable != "" {
			return text == fmt.Sprintf("a format specification for argument '%s' doesn't exist in '%s'", k.Variable, target)
		}
		if k.Reason == "type" && (k.Family == "c" || k.Family == "perl") && k.Argument > 0 &&
			(k.SourceField == "msgid" || k.SourceField == "msgid_plural" && e.HasPlural) {
			return text == fmt.Sprintf("format specifications in '%s' and '%s' for argument %d are not the same", k.SourceField, target, k.Argument)
		}
	}
	return false
}

func (a *poAssessment) associateNative(entries []decodedPoEntry) {
	r := &a.native
	if r.status != CheckFailed || r.input == "" || len(a.findings.items) == 0 {
		return
	}
	byEntry := make(map[int][]FormatFindingKey)
	for k := range a.findings.index {
		byEntry[k.EntryInstance] = append(byEntry[k.EntryInstance], k)
	}
	match := func(line msgfmtLine, iLine int) int {
		body, ok := strings.CutPrefix(line.text, r.input+":")
		if !ok || line.kind != msgfmtDiagnostic {
			return 0
		}
		number, text, _ := strings.Cut(body, ": ")
		n, err := strconv.Atoi(number)
		if err != nil || n < 1 || strconv.Itoa(n) != number {
			return 0
		}
		i := sort.Search(len(entries), func(i int) bool { return entries[i].LastLine >= n })
		if i == len(entries) || entries[i].FirstLine > n || i+1 < len(entries) && entries[i+1].FirstLine <= n {
			return 0
		}
		e := entries[i]
		if e.Obsolete || e.DecodeErr != nil {
			return 0
		}
		var key FormatFindingKey
		for _, k := range byEntry[e.Instance] {
			if k.Path == e.Path && k.Revision == e.Revision && k.FirstLine == e.FirstLine && k.LastLine == e.LastLine && k.nativeText(e.rawPoEntry, text) {
				if key.Rule != "" {
					return 0
				}
				key = k
			}
		}
		if key.Rule == "" {
			return 0
		}
		end := iLine + 1
		for end < len(r.lines) && r.lines[end].kind == msgfmtDiagnostic && strings.HasPrefix(r.lines[end].text, "  ") && !strings.HasPrefix(r.lines[end].text, r.input+":") {
			line.text += "\n" + r.lines[end].text
			end++
		}
		a.findings.Add(FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel, Sources: []string{"native"}, NativeDetails: []string{line.text}})
		return end
	}
	var kept []msgfmtLine
	for i := 0; i < len(r.lines); {
		if end := match(r.lines[i], i); end > 0 {
			i = end
			continue
		}
		kept = append(kept, r.lines[i])
		i++
	}
	r.lines = kept
}
