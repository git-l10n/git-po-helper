package util

import (
	"regexp"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Split after native evidence has been associated with Git and Go findings.
// Keep the original assessment intact, including the exit status of msgfmt.
func (a poAssessment) reportCatalog(prompt, headerPrompt, title string) {
	headers := FormatFindings{coverage: a.findings.coverage}
	body := FormatFindings{coverage: a.findings.coverage}
	for _, f := range a.findings.items {
		if a.headerFinding(f) {
			headers.Add(f)
		} else {
			body.Add(f)
		}
	}
	syntax := a.partition(&headers)
	if a.core != nil {
		a.core.remap(&headers, a.entries)
		a.core.remap(&body, a.entries)
		for i, m := range syntax {
			syntax[i].line = a.core.lines[m.line]
			syntax[i].text = a.core.clean(m.text)
		}
	}
	if file := currentPOFile(); file != nil {
		file.countFindings("header", headers)
		if a.native.status == CheckError {
			file.executionError("msgfmt")
		}
		if a.configErr != nil {
			file.executionError("configuration")
		}
		if a.extractionErr != nil {
			file.executionError("extraction")
		}
		if a.native.input != "" && a.native.status == CheckPassed {
			file.syntaxPassed++
		} else if a.native.status == CheckFailed {
			file.syntaxFailed++
		}
		for _, m := range syntax {
			if m.primary && (m.level == log.WarnLevel || a.native.status == CheckFailed) {
				file.count("syntax", "msgfmt", m.level, 1)
			}
		}
	}
	poAssessment{findings: headers}.reportFindings(headerPrompt, "PO header")
	outputFor(a.native.status).reportSyntax(title, prompt, syntax)
	a.findings = body
	a.reportCompatibility(prompt)
}

func (a poAssessment) headerFinding(f FormatFinding) bool {
	switch f.Rule {
	case "format.header":
		return f.Reason == "duplicate header"
	case "format.plural":
		return f.MsgID == "" || f.Reason == "missing Plural-Forms"
	case "encoding.raw", "encoding.translation":
		for _, e := range a.entries {
			if e.FirstLine > f.FirstLine {
				break
			}
			if e.Header != nil && len(e.Fields) > 0 && f.FirstLine >= e.Fields[0].FirstLine && f.FirstLine <= e.LastLine {
				return true
			}
		}
	}
	return strings.HasPrefix(f.Rule, "header.")
}

type syntaxMessage struct {
	primary bool
	line    int
	level   log.Level
	text    string
}

var (
	msgfmtPosition = regexp.MustCompile(`^([0-9]+):(?:[0-9]+:)? (.*)$`)
	missingField   = regexp.MustCompile(`^header field '([^']+)' missing in header$`)
)

// collectMsgfmt forces LC_ALL=C. Strip only known prefixes: the filename
// itself can contain colons, and a diagnostic can quote "warning:".
func (r msgfmtResult) diagnostic(text string) (int, string, bool) {
	if program, rest, ok := strings.Cut(text, ": "); ok && (program == "msgfmt" || strings.HasSuffix(program, "/msgfmt")) {
		text = rest
	}
	var line int
	if body, ok := strings.CutPrefix(text, r.input+":"); ok && r.input != "" {
		text = strings.TrimPrefix(body, " ")
		if m := msgfmtPosition.FindStringSubmatch(text); m != nil {
			line, _ = strconv.Atoi(m[1])
			text = m[2]
		}
	}
	body, warning := strings.CutPrefix(text, "warning: ")
	return line, body, warning
}

const nativePluralZero = "plural expression can produce division by zero"

func nativeHeaderMessage(text string) bool {
	return strings.HasPrefix(text, "header field ") ||
		strings.HasPrefix(text, "PO file header ") ||
		strings.HasPrefix(text, "Charset ") ||
		strings.HasPrefix(text, "present charset ") ||
		strings.HasPrefix(text, "...but header entry ") ||
		strings.HasPrefix(text, "invalid plural expression") ||
		text == nativePluralZero ||
		strings.HasPrefix(text, "invalid nplurals") ||
		strings.HasPrefix(text, "nplurals = ") && !strings.HasSuffix(text, "...")
}

// A missing field according to gettext can coexist with a differently
// spelled or malformed Git declaration. Only merge confirmed matches.
func (f FormatFinding) matchesHeader(text string) bool {
	if field := missingField.FindStringSubmatch(text); field != nil {
		return f.SourceField == field[1] &&
			(strings.HasPrefix(f.Reason, "missing ") || f.Reason == "project name is not defined in PO file")
	}
	if f.FirstLine > 0 && text == "header field '"+f.SourceField+"' still has the initial default value" {
		switch f.Rule {
		case "header.project", "header.language", "header.mime", "header.transfer":
			return true
		}
	}
	switch f.Rule {
	case "header.mime":
		return strings.HasPrefix(text, "Charset missing in header.") && strings.HasPrefix(f.Reason, "missing Content-Type:")
	case "header.structure":
		return strings.HasPrefix(f.Reason, "expected one active PO header, found 0;") &&
			strings.HasPrefix(text, "PO file header missing or invalid")
	case "format.plural":
		switch f.Reason {
		case "missing Plural-Forms":
			return strings.HasPrefix(text, "...but header entry lacks ")
		case "invalid nplurals":
			return text == "invalid nplurals value" || strings.HasPrefix(text, "...but header entry lacks a \"nplurals=")
		case errPluralZero.Error():
			return text == nativePluralZero
		case "invalid plural expression":
			return text == f.Reason || strings.HasPrefix(text, "...but header entry lacks a \"plural=")
		}
	}
	return false
}

func addNativeHeader(headers *FormatFindings, line, headerLine int, uniquePlural bool, main string, lines []msgfmtLine, level log.Level) {
	// Keep suggestions for display, but compare only the diagnostic itself.
	text := main
	for _, continuation := range lines[1:] {
		text += " " + strings.TrimPrefix(strings.TrimSpace(continuation.text), "warning: ")
	}
	key := FormatFindingKey{Rule: "msgfmt.header", Reason: text, FirstLine: line}
	var details []string
	for _, f := range headers.items {
		if f.Rule == "format.plural" {
			// The msgstr position alone cannot identify a repeated declaration.
			if line == 0 || !uniquePlural && f.Reason != "missing Plural-Forms" {
				continue
			}
		}
		if (line == 0 || line == headerLine) && f.matchesHeader(main) {
			if len(details) != 0 {
				// More than one candidate. Keep the original diagnostic.
				key = FormatFindingKey{Rule: "msgfmt.header", Reason: text, FirstLine: line}
				details = nil
				break
			}
			key = f.FormatFindingKey
			for _, raw := range lines {
				details = append(details, raw.text)
			}
		}
	}
	headers.Add(FormatFinding{FormatFindingKey: key, Level: level, Sources: []string{"native"}, NativeDetails: details})
}

func (a poAssessment) partition(headers *FormatFindings) []syntaxMessage {
	r := a.native
	var headerLine int
	var uniquePlural bool
	for _, e := range a.entries {
		if e.Header != nil && len(e.Fields) >= 2 {
			if headerLine != 0 {
				headerLine = 0 // ambiguous header
				break
			}
			headerLine = e.Fields[1].FirstLine
			uniquePlural = e.Evidence != nil && len(e.Evidence.lookup("Plural-Forms")) == 1
		}
	}
	var syntax []syntaxMessage
	for i := 0; i < len(r.lines); i++ {
		start := i
		raw := r.lines[i]
		// The direct report has a table. Preserve diagnostics and verbose detail.
		if raw.kind == msgfmtStatistics && r.status == CheckPassed && !log.IsLevelEnabled(log.DebugLevel) {
			if inv := reportingCheck.Load(); inv != nil && inv.poReport != nil && inv.ReportFormat != "" {
				continue
			}
		}
		line, body, warning := r.diagnostic(raw.text)
		level := log.InfoLevel
		if warning {
			level = log.WarnLevel
		} else if r.status != CheckPassed && raw.kind != msgfmtStatistics {
			level = log.ErrorLevel
		}
		header := raw.kind == msgfmtDiagnostic && nativeHeaderMessage(body)
		if body == "message catalog has plural form translations..." && i+1 < len(r.lines) {
			if _, next, _ := r.diagnostic(r.lines[i+1].text); strings.HasPrefix(next, "...but header entry ") {
				continue // the following line identifies the missing declaration
			}
		}
		for i+1 < len(r.lines) && r.lines[i+1].kind == msgfmtDiagnostic &&
			strings.HasPrefix(r.lines[i+1].text, "  ") && !strings.HasPrefix(r.lines[i+1].text, r.input+":") {
			i++
			if !header {
				raw.text += "\n" + r.lines[i].text
			}
		}
		if header {
			addNativeHeader(headers, line, headerLine, uniquePlural, body, r.lines[start:i+1], level)
		} else {
			primary := raw.kind == msgfmtDiagnostic && raw.text != "" && !strings.HasPrefix(body, "...this is the location of the first definition")
			// msgfmt locates the declaration and mismatched entry separately.
			// Keep both locations visible, but count the pair only once.
			if primary && start > 0 && strings.HasPrefix(body, "...but some messages have ") {
				_, prev, _ := r.diagnostic(r.lines[start-1].text)
				primary = !(strings.HasPrefix(prev, "nplurals = ") && strings.HasSuffix(prev, "..."))
			}
			if line > 0 && a.core == nil {
				// Keep any column and continuation text. Core locations are
				// resolved separately from the untouched msgmerge diagnostics.
				prefix := r.input + ":" + strconv.Itoa(line) + ":"
				if _, rest, ok := strings.Cut(raw.text, prefix); ok {
					raw.text = strings.TrimPrefix(rest, " ")
					if !strings.HasPrefix(rest, " ") {
						raw.text = "column " + rest
					}
				}
			}
			syntax = append(syntax, syntaxMessage{primary: primary, level: level, line: line, text: raw.text})
		}
	}
	if r.err != nil {
		syntax = append(syntax, syntaxMessage{level: log.ErrorLevel, text: r.err.Error()})
	}
	return syntax
}

func (out diagnosticOutput) reportSyntax(title, prompt string, messages []syntaxMessage) {
	level := log.TraceLevel
	for _, m := range messages {
		if log.IsLevelEnabled(m.level) {
			level = min(level, m.level)
		}
	}
	if level == log.TraceLevel {
		return
	}
	reportMu.Lock()
	defer reportMu.Unlock()
	out.reportSectionStart(level, title)
	for _, m := range messages {
		if log.IsLevelEnabled(m.level) {
			for _, line := range strings.Split(m.text, "\n") {
				out.writeReportLine(m.level, promptAtLine(prompt, m.line), diagnosticLine(line), reportNested)
			}
		}
	}
}
