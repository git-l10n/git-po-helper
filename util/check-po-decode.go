package util

import (
	"fmt"
	"strings"
)

// decodedPoField retains the declaration and its original index. Value is
// decoded bytes, not the escaped spelling stored by GettextEntry.
type decodedPoField struct {
	rawPoLine
	Value string
}

// Decode each literal separately. Gettext truncates a literal at a NUL
// byte but still appends subsequent literals.
func decodePoLiteral(s string, record func(int, int, byte)) (value, rest string, ok bool) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		start := i
		switch s[i] {
		case '"':
			value, _, _ = strings.Cut(b.String(), "\x00")
			return value, s[i+1:], true
		case '\\':
			i++
			if i == len(s) {
				return "", "", false
			}
			if s[i] == 'x' || s[i] >= '0' && s[i] <= '7' {
				escaped, end := numericEscapeByte(s, i)
				if end < i {
					return "", "", false
				}
				b.WriteByte(escaped)
				i = end
			} else if k := strings.IndexByte("abfv", s[i]); k >= 0 {
				b.WriteByte("\a\b\f\v"[k])
			} else if strings.IndexByte("ntr\"\\", s[i]) >= 0 {
				b.WriteString(poUnescape(s[i-1 : i+1]))
			} else {
				return "", "", false
			}
		default:
			b.WriteByte(s[i])
		}
		if record != nil {
			c := b.String()[b.Len()-1]
			record(start, i, c)
			if c == 0 {
				record = nil
			}
		}
	}
	return "", "", false
}

type poPosition struct{ line, column int }

type literalObserver func(poPosition, poPosition, byte)

func physicalLineOffsets(data []byte) []int {
	starts := []int{0}
	for i, c := range data {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// Replay only the original fragments of a suspect field. Never interpret
// escapes in the decoded value. NUL does not advance the gettext offset.
func traceTranslation(group []rawPoLine, visit func(int, poPosition, poPosition, byte)) {
	var out strings.Builder
	n := 0
	for i, line := range group {
		if !line.appendLiterals(&out, i == 0 && len(group) > 1, nil, func(first, last poPosition, c byte) {
			visit(n, first, last, c)
			if c != 0 {
				n++
			}
		}) {
			return
		}
	}
}

func (line rawPoLine) appendLiterals(out *strings.Builder, continued bool, h *headerEvidence, observe literalObserver) bool {
	const space = " \t\r\f\v"
	raw := strings.ReplaceAll(line.Raw, "\\\n", "")
	s := strings.TrimLeft(raw, space)
	s = strings.TrimLeft(strings.TrimPrefix(s, "#~"), space)
	key, _, _ := strings.Cut(s, "\"")
	name := strings.TrimRight(key, space)
	if line.Kind == poLineMsgstrN {
		sub, ok := strings.CutPrefix(name, "msgstr")
		if !ok || strings.TrimLeft(sub, space) != "["+line.Index+"]" {
			return false
		}
	} else if line.Kind == poLineQuotedString {
		if name != "" {
			return false
		}
	} else if classifyPoLine(name+" ") != line.Kind || strings.ContainsAny(name, space) {
		return false
	}
	s = s[len(key):]
	if s == "" {
		return continued
	}
	var record func(int, int, byte)
	if h != nil || observe != nil {
		part, rest, _ := strings.Cut(line.Raw, "\\\n")
		physical, limit := line.FirstLine, len(part)
		base := -line.column
		position := func(i int) poPosition {
			offset := len(raw) - len(s) + i
			for offset >= limit && rest != "" {
				base = limit
				part, rest, _ = strings.Cut(rest, "\\\n")
				limit += len(part)
				physical++
			}
			return poPosition{physical, offset - base}
		}
		record = func(start, end int, c byte) {
			first, last := position(start), position(end)
			if observe != nil {
				observe(first, last, c)
			}
			if h == nil || c == 0 {
				return
			}
			if h.pending.Len() == 0 {
				h.first = first.line
			}
			h.last = last.line
			if c == '\n' {
				h.finish()
			} else {
				h.pending.WriteByte(c)
			}
		}
	}
	for strings.HasPrefix(s, "\"") {
		value, rest, ok := decodePoLiteral(s, record)
		if !ok {
			return false
		}
		out.WriteString(value)
		s = strings.TrimLeft(rest, space)
	}
	return s == "" || s[0] == '#'
}

// decodedFields preserves declaration order even for repeated or sparse
// forms. Leave the raw entry intact for recovery if any field fails.
func (e rawPoEntry) decodedFields() ([]decodedPoField, error) {
	return e.decodeWithEvidence(nil)
}

func (e rawPoEntry) decodeWithEvidence(header **headerEvidence) ([]decodedPoField, error) {
	var fields []decodedPoField
	for i := 0; i < len(e.Lines); {
		line := e.Lines[i]
		i++
		if line.Kind >= poLineComment && line.Kind <= poLineObsoletePrev {
			continue
		}
		var out strings.Builder
		continued := i < len(e.Lines) && e.Lines[i].Kind == poLineQuotedString
		possible := header != nil && line.Kind == poLineMsgid && !e.HasContext && !e.Obsolete
		var h *headerEvidence
		if header != nil && line.Kind == poLineMsgstr && len(fields) == 1 {
			h = *header
		}
		valid := line.Kind >= poLineMsgctxt && line.Kind <= poLineMsgstrN && line.appendLiterals(&out, continued, h, nil)
		if possible && out.Len() == 0 {
			*header = new(headerEvidence)
		}
		if !valid {
			return nil, fmt.Errorf("invalid PO field at line %d", line.FirstLine)
		}
		for i < len(e.Lines) && e.Lines[i].Kind == poLineQuotedString {
			valid := e.Lines[i].appendLiterals(&out, false, h, nil)
			if possible && out.Len() != 0 {
				*header = nil
			}
			if !valid {
				return nil, fmt.Errorf("invalid PO continuation at line %d", e.Lines[i].FirstLine)
			}
			line.LastLine = e.Lines[i].LastLine
			i++
		}
		fields = append(fields, decodedPoField{line, out.String()})
	}
	if header != nil && *header != nil {
		if len(fields) == 2 && fields[0].Kind == poLineMsgid && fields[1].Kind == poLineMsgstr {
			(*header).msgid, (*header).msgstr = fields[0].FirstLine, fields[1].FirstLine
			(*header).finish()
			(*header).origin = headerOriginal
		} else {
			*header = nil
		}
	}
	return fields, nil
}
