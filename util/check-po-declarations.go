package util

import (
	"fmt"
	"strings"

	log "github.com/sirupsen/logrus"
)

type headerIssue struct {
	rule, field, message string
	first, last          int
	level                log.Level
}

func (i headerIssue) status() CheckResult {
	if i.level <= log.ErrorLevel {
		return CheckFailed
	}
	return CheckPassed
}

func duplicateDeclaration(name string, fields []headerDeclaration) headerIssue {
	var lines []string
	for _, f := range fields {
		line := fmt.Sprint(f.first)
		if f.first != f.last {
			line += fmt.Sprintf("-%d", f.last)
		}
		lines = append(lines, line)
	}
	end := len(lines) - 1
	message := fmt.Sprintf("duplicate %s at lines %s and %s", name, strings.Join(lines[:end], ", "), lines[end])
	return headerIssue{"header.duplicate", name, message, fields[0].first, fields[end].last, log.ErrorLevel}
}

func (p projectPolicy) declarations(entries []decodedPoEntry, pot bool) (*headerEvidence, []headerIssue) {
	if p == genericProject {
		return nil, nil
	}
	return checkGitDeclarations(entries, pot)
}

// Project-only checks also apply to standalone POT inputs. An unverified
// candidate belongs to extraction diagnostics, never to missing-field rules.
func checkGitDeclarations(entries []decodedPoEntry, projectOnly bool) (*headerEvidence, []headerIssue) {
	headers := projectHeaders(entries)
	for _, h := range headers {
		if h.origin == headerUnknown {
			return nil, nil
		}
	}
	const project = "Project-Id-Version"
	if len(headers) != 1 {
		msg := fmt.Sprintf("expected one active PO header, found %d; cannot determine required %s", len(headers), project)
		line := 0
		if len(headers) > 1 {
			line = headers[1].msgid
		}
		return nil, []headerIssue{{"header.structure", project, msg, line, line, log.ErrorLevel}}
	}
	h := headers[0]
	var issues []headerIssue
	fields := h.lookup(project)
	switch len(fields) {
	case 0:
		issues = append(issues, headerIssue{"header.project", project, "missing " + project, h.msgstr, h.msgstr, log.ErrorLevel})
	case 1:
		f := fields[0]
		words := strings.Fields(f.value)
		if len(words) == 0 || !strings.EqualFold(words[0], "Git") {
			msg := fmt.Sprintf("expected Git in Project-Id-Version at line %d, got %q", f.first, strings.TrimSpace(f.value))
			issues = append(issues, headerIssue{"header.project", project, msg, f.first, f.last, log.ErrorLevel})
		}
	default:
		issues = append(issues, duplicateDeclaration(project, fields))
	}
	if !projectOnly {
		for _, name := range []string{"Language", "Content-Type", "Content-Transfer-Encoding", "Plural-Forms"} {
			if matches := h.lookup(name); len(matches) > 1 {
				issues = append(issues, duplicateDeclaration(name, matches))
			}
		}
	}
	return h, issues
}
