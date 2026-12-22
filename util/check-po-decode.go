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
func decodePoLiteral(s string) (value, rest string, ok bool) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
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
	}
	return "", "", false
}

func (line rawPoLine) appendLiterals(out *strings.Builder, continued bool) bool {
	const space = " \t\r\f\v"
	s := strings.TrimLeft(strings.ReplaceAll(line.Raw, "\\\n", ""), space)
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
	for strings.HasPrefix(s, "\"") {
		value, rest, ok := decodePoLiteral(s)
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
	var fields []decodedPoField
	for i := 0; i < len(e.Lines); {
		line := e.Lines[i]
		i++
		if line.Kind >= poLineComment && line.Kind <= poLineObsoletePrev {
			continue
		}
		var out strings.Builder
		continued := i < len(e.Lines) && e.Lines[i].Kind == poLineQuotedString
		if line.Kind < poLineMsgctxt || line.Kind > poLineMsgstrN || !line.appendLiterals(&out, continued) {
			return nil, fmt.Errorf("invalid PO field at line %d", line.FirstLine)
		}
		for i < len(e.Lines) && e.Lines[i].Kind == poLineQuotedString {
			if !e.Lines[i].appendLiterals(&out, false) {
				return nil, fmt.Errorf("invalid PO continuation at line %d", e.Lines[i].FirstLine)
			}
			line.LastLine = e.Lines[i].LastLine
			i++
		}
		fields = append(fields, decodedPoField{line, out.String()})
	}
	return fields, nil
}
