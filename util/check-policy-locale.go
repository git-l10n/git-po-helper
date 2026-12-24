package util

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/git-l10n/git-po-helper/data"
	log "github.com/sirupsen/logrus"
)

type localeState uint8

const (
	localeInvalid localeState = iota
	localeReview
	localeComparable
)

type headerLocale struct {
	expected, raw, canonical string
	state                    localeState
}

// Split the ISO identity from variants, codeset and modifier. Preserve the
// entire suffix so that an unknown extension never counts as an exact match.
const localeToken = `[a-zA-Z0-9]+(?:[-_][a-zA-Z0-9]+)*`

var headerLanguage = regexp.MustCompile(
	`^([a-zA-Z]{2,3})(?:[-_]([a-zA-Z]{4}))?(?:[-_]([a-zA-Z]{2}))?` +
		`((?:[-_](?:[a-zA-Z0-9]{5,8}|[0-9][a-zA-Z0-9]{3}))*` +
		`(?:[-_][0-9a-wy-zA-WY-Z](?:[-_][a-zA-Z0-9]{2,8})+)*` +
		`(?:[-_][xX](?:[-_][a-zA-Z0-9]{1,8})+)?` +
		`(?:\.` + localeToken + `)?(?:@` + localeToken + `)?)$`)

func languageParts(value string) (base, suffix string) {
	m := headerLanguage.FindStringSubmatch(value)
	if m == nil {
		return "", ""
	}
	// Extension singletons must be unique before private use starts.
	suffix, _, _ = strings.Cut(m[4], ".")
	suffix, _, _ = strings.Cut(suffix, "@")
	seen := make(map[string]bool)
	for _, tag := range strings.FieldsFunc(strings.ToLower(suffix), func(r rune) bool { return r == '-' || r == '_' }) {
		if tag == "x" {
			break
		}
		if seen[tag] {
			return "", ""
		}
		seen[tag] = len(tag) == 1
	}
	base = strings.ToLower(m[1])
	if data.GetLanguageName(base) == "" {
		return "", ""
	}
	if m[2] != "" {
		_, script := data.GetScriptNameInsensitive(m[2])
		if script == "" {
			return "", ""
		}
		base += "_" + script
	}
	if m[3] != "" {
		_, region := data.GetLocationNameInsensitive(m[3])
		if region == "" {
			return "", ""
		}
		base += "_" + region
	}
	return base, m[4]
}

func checkGitLocale(path string, h *headerEvidence) (headerLocale, []headerIssue) {
	name, ok := strings.CutSuffix(filepath.Base(path), ".po")
	result := headerLocale{expected: name}
	if errs := ValidateLocale(name); !ok || len(errs) != 0 {
		msg := fmt.Sprintf("invalid PO filename %q", path)
		if len(errs) != 0 {
			msg += ": " + errs[0].Error()
		}
		return result, []headerIssue{{"header.filename", "", msg, 0, 0, log.ErrorLevel}}
	}
	if h == nil || h.origin == headerUnknown {
		return result, nil
	}
	fields := h.lookup("Language")
	if len(fields) > 1 {
		return result, nil // already reported by checkGitDeclarations
	}
	if len(fields) == 0 {
		return result, []headerIssue{{"header.language", "Language", "missing Language", h.msgstr, h.msgstr, log.ErrorLevel}}
	}
	f := fields[0]
	result.raw = strings.TrimSpace(f.value)
	base, suffix := languageParts(result.raw)
	result.canonical = base + suffix
	issue := headerIssue{field: "Language", first: f.first, last: f.last, level: log.ErrorLevel}
	switch {
	case base == "":
		issue.rule = "header.language"
		issue.message = fmt.Sprintf("invalid Language %q", result.raw)
	case base != name:
		result.state = localeComparable
		issue.rule = "header.locale-mismatch"
		issue.message = fmt.Sprintf("expected Language %q, got %q", name, result.raw)
	case suffix != "":
		result.state = localeReview
		issue.rule, issue.level = "header.locale-review", log.WarnLevel
		issue.message = fmt.Sprintf("review extension in Language %q for %q", result.raw, name)
	default:
		result.state = localeComparable
		return result, nil
	}
	return result, []headerIssue{issue}
}
