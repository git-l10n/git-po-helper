package util

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

func catalogPrompt(path, revision string) string {
	if revision != "" {
		path += "@" + AbbrevCommit(revision)
	}
	return "[" + path + "]"
}

func (f FormatFinding) location(prompt string) string {
	if f.Phase == "policy" {
		prompt = catalogPrompt(f.Path, f.Revision)
	}
	if prompt == "" && f.Path != "" {
		prompt = "[" + f.Path + "]"
	}
	return promptAtLine(prompt, f.FirstLine)
}

func promptAtLine(prompt string, line int) string {
	if line > 0 {
		basePrompt, core := strings.CutSuffix(prompt, coreSuffix)
		base, bracket := strings.CutSuffix(basePrompt, "]")
		prompt = base + ":" + strconv.Itoa(line)
		if bracket {
			prompt += "]"
		}
		if core {
			prompt += coreSuffix
		}
	}
	return diagnosticLine(prompt)
}

func (f FormatFinding) summary() string {
	form, arg := "", ""
	if f.HasForm {
		form = fmt.Sprintf("msgstr[%d] ", f.Form)
	}
	if f.Argument > 0 {
		arg = fmt.Sprintf("argument %d", f.Argument)
	}
	prefix := f.Family + "-format: "
	switch f.Rule {
	case "format.argument-mismatch":
		switch f.Reason {
		case "type":
			return prefix + form + arg + " expects " + f.Expected + ", got " + f.Actual
		case "missing", "extra":
			if f.Variable != "" {
				return prefix + form + f.Reason + " variable $" + f.Variable
			}
			return prefix + form + f.Reason + " " + arg + " (" + f.Expected + f.Actual + ")"
		}
		if f.Reason != "" {
			reason := f.Reason
			if form != "" {
				reason = strings.TrimSuffix(reason, " in msgstr")
				reason = strings.TrimSuffix(reason, " msgstr")
			}
			msg := prefix + form + reason
			if arg != "" {
				msg += " (" + arg + ")"
			}
			if strings.HasPrefix(reason, "unsupported directive") {
				msg += ": " + f.Actual
			}
			return msg
		}
	case "format.flags":
		if f.Reason == "conflict" {
			return "conflicting flags: " + f.Actual
		}
		return prefix + "flag " + f.Reason + " (expected " + f.Expected + ", got " + f.Actual + ")"
	case "format.newline":
		field, rest, ok := strings.Cut(f.Actual, " ")
		if ok {
			if form != "" {
				field = strings.TrimSpace(form)
			}
			if rest == "without newline" {
				return field + " does not " + f.Reason + " with '\\n'"
			}
			return field + " unexpectedly " + f.Reason + "s with '\\n'"
		}
	case "format.compatibility", "format.header", "format.plural", "msgfmt.header":
		msg := form + f.Reason
		if f.Expected != "" {
			return msg + " (expected " + f.Expected + ", got " + f.Actual + ")"
		}
		if f.Actual != "" {
			msg += ": " + f.Actual
		}
		return msg
	}
	return strings.TrimSpace(f.Rule + " " + f.Reason + " " + form + arg)
}

func formatSources(sources []string) []string {
	var names []string
	for _, name := range []string{"Go", "native", "Git POT"} {
		if slices.Contains(sources, name) {
			names = append(names, name)
		}
	}
	names = appendDistinct(names, sources)
	for i, name := range names {
		switch name {
		case "native":
			names[i] = "msgfmt"
		case "Git POT":
			names[i] = "POT"
		}
	}
	return names
}

// Collapse consecutive minor releases only. Keep gaps and patch points explicit.
func compactTargets(points []string) string {
	var parts []string
	for len(points) > 0 {
		start := points[0]
		major, minor, _ := strings.Cut(start, ".")
		n, err := strconv.Atoi(minor)
		i := 1
		for err == nil && i < len(points) && points[i] == major+"."+strconv.Itoa(n+i) {
			i++
		}
		if i >= 3 {
			start += "–" + points[i-1]
		} else {
			i = 1
		}
		parts = append(parts, start)
		points = points[i:]
	}
	return strings.Join(parts, ", ")
}

// Merged template evidence may append older versions after newer ones.
func orderedTargets(points []string) []string {
	if len(points) < 2 {
		return points
	}
	var ordered []string
	for _, group := range formatMatrix {
		for _, point := range group.Versions {
			if slices.Contains(points, point) {
				ordered = append(ordered, point)
			}
		}
	}
	return appendDistinct(ordered, points)
}

func (s *FormatFindings) targetLabel(points []string) string {
	if len(points) == 0 {
		return ""
	}
	var all []string
	if s.coverage != nil {
		for _, group := range s.coverage.groups {
			all = append(all, group.Versions...)
		}
	}
	switch {
	case slices.Equal(points, all):
		return ""
	case len(points) < len(all) && slices.Equal(points, all[:len(points)]):
		return "gettext <= " + points[len(points)-1]
	case len(points) < len(all) && slices.Equal(points, all[len(all)-len(points):]):
		return "gettext >= " + points[0]
	}
	return "gettext " + compactTargets(points)
}

func (s *FormatFindings) report(prompt string) {
	poAssessment{findings: *s}.reportCompatibility(prompt)
}

func (a poAssessment) reportCompatibility(prompt string) {
	currentPOFile().countFindings("format", a.findings)
	if a.warning != "" {
		currentPOFile().count("format", "coverage", log.WarnLevel, 1)
	}
	a.reportFindings(prompt, "PO format compatibility")
}

func (a poAssessment) reportFindings(prompt, title string) {
	// Keep tool errors separate from any findings recovered from the same file.
	if reportOutput() != outputFor(CheckError) && (a.configErr != nil || a.extractionErr != nil) {
		var errors []diagnostic
		for _, err := range []error{a.configErr, a.extractionErr} {
			if err != nil {
				errors = append(errors, diagnostic{Message: err.Error()})
			}
		}
		outputFor(CheckError).reportDiagnostics(title, log.ErrorLevel, reportAlways, prompt, errors)
		a.configErr, a.extractionErr = nil, nil
	}
	items := a.findings.Ordered()
	level := log.TraceLevel
	if a.warning != "" && log.IsLevelEnabled(log.WarnLevel) {
		level = log.WarnLevel
	}
	if a.configErr != nil || a.extractionErr != nil {
		level = log.ErrorLevel
	}
	for _, f := range items {
		if log.IsLevelEnabled(f.Level) {
			level = min(level, f.Level)
		}
	}
	if level == log.TraceLevel {
		return
	}
	reportMu.Lock()
	defer reportMu.Unlock()
	out := reportOutput()
	out.reportSectionStart(level, title)
	if a.warning != "" && log.IsLevelEnabled(log.WarnLevel) {
		out.writeReportLine(log.WarnLevel, diagnosticLine(prompt), diagnosticLine(a.warning), reportNested)
	}
	for _, err := range []error{a.configErr, a.extractionErr} {
		if err != nil {
			out.writeReportLine(log.ErrorLevel, diagnosticLine(prompt), diagnosticLine(err.Error()), reportNested)
		}
	}
	verbose := log.IsLevelEnabled(log.DebugLevel)
	for _, f := range items {
		if !log.IsLevelEnabled(f.Level) {
			continue
		}
		loc := f.location(prompt)
		if f.unicodeInfo != nil {
			d := f.unicodeInfo.diagnostic(f, verbose)
			out.writeReportLine(f.Level, loc, diagnosticLine(d.Message), reportNested)
			out.writeDetails(f.Level, loc, d.Details)
			continue
		}
		msg, names := f.summary(), formatSources(f.Sources)
		points := orderedTargets(f.TargetGroups)
		if !verbose {
			if label := a.findings.targetLabel(points); label != "" {
				names = append(names, label)
			}
			if len(names) > 0 {
				msg += " [" + strings.Join(names, ", ") + "]"
			}
		}
		out.writeReportLine(f.Level, loc, diagnosticLine(msg), reportNested)
		if verbose {
			var details []diagnosticDetail
			if !strings.HasPrefix(msg, f.Rule) {
				details = append(details, diagnosticDetail{"Rule", []string{f.Rule}})
			}
			if len(names) > 0 {
				details = append(details, diagnosticDetail{"Sources", []string{strings.Join(names, ", ")}})
			}
			if len(f.TargetGroups) > 0 {
				details = append(details, diagnosticDetail{"Targets", []string{compactTargets(points)}})
			}
			if f.Expected == "valid format" {
				details = append(details, diagnosticDetail{"Actual", []string{f.Actual}})
			}
			out.writeDetails(f.Level, loc, append(details, diagnosticDetail{"msgfmt", f.NativeDetails}))
		}
	}
}
