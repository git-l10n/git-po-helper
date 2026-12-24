package util

import (
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

// RFC 2045 tokens and quoted strings. Consume one parameter at a time:
// mime.ParseMediaType collapses repeated parameters with equal values.
const mimeToken = `[^\x00-\x20\x7f-\x{10FFFF}()<>@,;:\\"/\[\]?=]+`

var (
	mimeParameter = regexp.MustCompile(`^;[ \t]*(` + mimeToken + `)[ \t]*=[ \t]*(` + mimeToken + `|"(?:[^"\\\r\n]|\\[^\r\n])*")[ \t]*`)
	mimeEscape    = regexp.MustCompile(`\\(.)`)
)

func gitContentType(value string) string {
	const expected = "expected Content-Type: text/plain; charset=UTF-8"
	media, _, _ := strings.Cut(value, ";")
	kind, subtype, ok := strings.Cut(media, "/")
	if !ok || !strings.EqualFold(strings.Trim(kind, " \t"), "text") ||
		!strings.EqualFold(strings.Trim(subtype, " \t"), "plain") {
		return expected
	}
	var charset string
	seen := false
	for rest := value[len(media):]; rest != ""; {
		param := mimeParameter.FindStringSubmatch(rest)
		if param == nil {
			return "invalid MIME parameter; " + expected
		}
		rest = rest[len(param[0]):]
		if strings.EqualFold(param[1], "charset") {
			if seen {
				return "duplicate charset parameter; " + expected
			}
			seen = true
			charset = param[2]
			if charset[0] == '"' {
				charset = mimeEscape.ReplaceAllString(charset[1:len(charset)-1], "$1")
			}
		}
	}
	if !strings.EqualFold(charset, "UTF-8") {
		return expected
	}
	return ""
}

func checkGitMIME(h *headerEvidence) []headerIssue {
	if h == nil {
		return nil
	}
	var issues []headerIssue
	const content, transfer = "Content-Type", "Content-Transfer-Encoding"
	switch fields := h.lookup(content); len(fields) {
	case 0:
		issues = append(issues, headerIssue{"header.mime", content, "missing Content-Type: text/plain; charset=UTF-8", h.msgstr, h.msgstr, log.ErrorLevel})
	case 1:
		f := fields[0]
		if reason := gitContentType(f.value); reason != "" {
			issues = append(issues, headerIssue{"header.mime", content, reason, f.first, f.last, log.ErrorLevel})
		}
	}
	switch fields := h.lookup(transfer); len(fields) {
	case 0:
		issues = append(issues, headerIssue{"header.transfer", transfer, "missing Content-Transfer-Encoding: 8bit", h.msgstr, h.msgstr, log.ErrorLevel})
	case 1:
		f := fields[0]
		if !strings.EqualFold(strings.Trim(f.value, " \t"), "8bit") {
			issues = append(issues, headerIssue{"header.transfer", transfer, "expected Content-Transfer-Encoding: 8bit", f.first, f.last, log.ErrorLevel})
		}
	}
	return issues
}
