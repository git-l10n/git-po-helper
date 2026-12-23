package util

import (
	"regexp"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

// Go accepts offsets such as +2400 and +0160. Require a numeric zone
// and restrict its components before parsing the calendar fields.
var gettextDate = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}(:[0-9]{2})?[+-]([01][0-9]|2[0-3])[0-5][0-9]$`)

func parseGettextDate(value string) (time.Time, bool) {
	value = strings.Trim(value, " \t")
	if !gettextDate.MatchString(value) {
		return time.Time{}, false
	}
	layout := "2006-01-02 15:04-0700"
	if len(value) != len(layout) {
		layout = "2006-01-02 15:04:05-0700"
	}
	date, err := time.ParseInLocation(layout, value, time.UTC)
	return date.UTC(), err == nil
}

type potCreationDate struct {
	date time.Time
	line int
}

func creationDate(entries []decodedPoEntry) *potCreationDate {
	headers := projectHeaders(entries)
	if len(headers) != 1 || headers[0].origin == headerUnknown {
		return nil
	}
	fields := headers[0].lookup("POT-Creation-Date")
	if len(fields) != 1 {
		return nil
	}
	date, ok := parseGettextDate(fields[0].value)
	if !ok {
		return nil
	}
	return &potCreationDate{date, fields[0].first}
}

func headerAdvice(h *headerEvidence, now func() time.Time) []headerIssue {
	if h == nil {
		return nil
	}
	if now == nil {
		now = time.Now
	}
	var issues []headerIssue
	for _, template := range []struct{ name, value string }{
		{"PO-Revision-Date", "YEAR-MO-DA HO:MI+ZONE"},
		{"Last-Translator", "FULL NAME <EMAIL@ADDRESS>"},
		{"Language-Team", "LANGUAGE <LL@li.org>"},
	} {
		fields := h.lookup(template.name)
		if len(fields) != 1 {
			continue
		}
		f := fields[0]
		issue := headerIssue{"header.placeholder", template.name, template.name + " still has the template value", f.first, f.last, log.WarnLevel}
		if strings.Trim(f.value, " \t") == template.value {
			issues = append(issues, issue)
		} else if template.name == "PO-Revision-Date" {
			issue.rule = "header.revision-date"
			date, ok := parseGettextDate(f.value)
			switch {
			case !ok:
				issue.message = "expected PO-Revision-Date with a numeric time zone, e.g. 2026-01-01 12:00+0000"
			case date.After(now().UTC().Add(24 * time.Hour)):
				issue.message = "PO-Revision-Date is more than 24 hours in the future"
			default:
				continue
			}
			issues = append(issues, issue)
		}
	}
	return issues
}
