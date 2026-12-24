package util

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type unicodeDiagnostic struct {
	code                   rune
	end, absolute          int
	review                 bool
	excerpt, fix, evidence string
}

// Redact before cropping, since the URL scheme may fall outside the
// excerpt. Preserve byte offsets into the original decoded field.
func redactUnicodeURLs(value string) string {
	if !strings.Contains(value, "://") {
		return value
	}
	return reportURL.ReplaceAllStringFunc(value, func(url string) string {
		if strings.ContainsAny(url, "@?#") {
			return strings.Repeat("*", len(url))
		}
		return url
	})
}

// Bound work per finding even for long fields full of control characters.
// Gettext drops NUL, so insert its marker at the traced byte boundary.
func (m unicodeMark) excerpt(value string) string {
	if m.position == 0 || m.offset > len(value) {
		return ""
	}
	const radius = 16
	left, right := m.offset, m.offset
	for i := 0; i < radius && left > 0; i++ {
		_, n := utf8.DecodeLastRuneInString(value[:left])
		left -= n
	}
	for i := 0; i <= radius && right < len(value); i++ {
		_, n := utf8.DecodeRuneInString(value[right:])
		right += n
	}
	var b strings.Builder
	if left > 0 {
		b.WriteRune('…')
	}
	write := func(s string) {
		for _, r := range s {
			switch {
			case r == '\\':
				b.WriteString(`\\`)
			case r == '<':
				b.WriteString(`\<`)
			case !unicode.IsPrint(r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || unicode.Is(unicode.Variation_Selector, r):
				fmt.Fprintf(&b, "<U+%04X>", r)
			default:
				b.WriteRune(r)
			}
		}
	}
	write(value[left:m.offset])
	fmt.Fprintf(&b, "<U+%04X>", m.code)
	after := m.offset + utf8.RuneLen(m.code)
	if m.code == 0 {
		after = m.offset
	}
	if after < right {
		write(value[after:right])
	}
	if right < len(value) {
		b.WriteRune('…')
	}
	return b.String()
}

func (u unicodeDiagnostic) advice(f FormatFinding) string {
	switch {
	case u.fix != "":
		return u.fix
	case f.SourceField == "file" && u.code == '\ufeff':
		return "Save the file as UTF-8 without a byte order mark."
	case u.review:
		return "Review the text direction against the source and remove unintended overrides."
	case f.Rule == bidiRule:
		return "Balance directional controls within this paragraph or remove the unmatched control."
	case f.Rule == invisibleRule || u.code == '\ufeff':
		return "Keep this character only if the translation needs it."
	case u.code == '\u2007' || u.code == '\u205f' || u.code == '\u2028' || u.code == '\u2029':
		return "Check the spacing and line breaks against the source."
	default:
		return fmt.Sprintf("Remove U+%04X.", u.code)
	}
}

func (u unicodeDiagnostic) diagnostic(f FormatFinding, verbose bool) diagnostic {
	reason := f.Reason
	if u.review {
		reason = "Review required: " + reason
	} else {
		reason = strings.ToUpper(reason[:1]) + reason[1:]
	}
	d := diagnostic{Message: fmt.Sprintf("%s (U+%04X).", reason, u.code)}
	add := func(label, value string) {
		if value != "" {
			d.Details = append(d.Details, diagnosticDetail{label, []string{value}})
		}
	}
	add("Translation", u.excerpt)
	where := f.SourceField
	if u.end > 0 {
		where += fmt.Sprintf(", characters %d–%d", f.Occurrence, u.end)
	} else if f.Occurrence > 0 {
		where += fmt.Sprintf(", character %d", f.Occurrence)
	}
	if verbose && u.absolute >= 0 {
		where += fmt.Sprintf(", byte offset %d", u.absolute)
	}
	if verbose && f.LastLine > f.FirstLine {
		where += fmt.Sprintf(", lines %d–%d", f.FirstLine, f.LastLine)
	}
	add("Location", where)
	add("Fix", u.advice(f))
	if verbose {
		add("Rule", f.Rule)
		add("Sources", strings.Join(f.Sources, ", "))
		add("Evidence", u.evidence)
	}
	return d
}
