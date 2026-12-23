package util

import (
	"bytes"
	"fmt"
	"slices"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

// checkGitUTF8 checks the original file independently of its charset
// declaration. A final comment may not belong to any decoded entry.
func checkGitUTF8(data []byte, entries []decodedPoEntry) []headerIssue {
	var issues []headerIssue
	if !utf8.Valid(data) {
		number, offset := 0, 0
		for line := range bytes.Lines(data) {
			number++
			start := offset
			offset += len(line)
			if utf8.Valid(line) {
				continue
			}
			for column := 0; column < len(line); {
				r, size := utf8.DecodeRune(line[column:])
				if r == utf8.RuneError && size == 1 {
					message := fmt.Sprintf("invalid UTF-8 at byte=%d, column %d", start+column, column+1)
					issues = append(issues, headerIssue{"encoding.raw", "file", message, number, number, log.ErrorLevel})
					break
				}
				column += size
			}
		}
	}
	var starts []int
	for _, entry := range entries {
		entry.eachTranslation(func(field decodedPoField, group []rawPoLine) {
			if utf8.ValidString(field.Value) || slices.ContainsFunc(group, func(l rawPoLine) bool {
				return invalidLiteralBytes(l.Raw, "UTF-8")
			}) {
				return
			}
			message := field.translationName() + " invalid UTF-8 after decoding PO escapes"
			if starts == nil {
				starts = physicalLineOffsets(data)
			}
			for i := 0; i < len(field.Value); {
				r, size := utf8.DecodeRuneInString(field.Value[i:])
				if r == utf8.RuneError && size == 1 {
					traceTranslation(group, func(n int, first, last poPosition, c byte) {
						if n == i && c != 0 {
							message += fmt.Sprintf(" at line %d byte=%d", first.line, starts[first.line-1]+first.column)
						}
					})
					break
				}
				i += size
			}
			issues = append(issues, headerIssue{"encoding.translation", field.translationName(), message, field.FirstLine, field.LastLine, log.ErrorLevel})
		})
	}
	return issues
}

func (field decodedPoField) translationName() string {
	if field.Kind == poLineMsgstrN {
		return "msgstr[" + field.Index + "]"
	}
	return "msgstr"
}

func (e decodedPoEntry) eachTranslation(visit func(decodedPoField, []rawPoLine)) {
	if e.Obsolete {
		return
	}
	fields := e.Fields
	for lines := e.Lines; len(lines) > 0; {
		line := lines[0]
		n := 1
		for n < len(lines) && lines[n].Kind == poLineQuotedString {
			n++
		}
		group := lines[:n]
		lines = lines[n:]
		if line.Kind >= poLineComment && line.Kind <= poLineObsoletePrev {
			continue
		}
		// The shared decoder emits one field per declaration group.
		var field decodedPoField
		if e.DecodeErr == nil {
			field, fields = fields[0], fields[1:]
		}
		if line.Kind != poLineMsgstr && line.Kind != poLineMsgstrN {
			continue
		}
		if e.DecodeErr != nil {
			// One malformed form must not hide a decodable sibling.
			direct, err := (rawPoEntry{Lines: group}).decodedFields()
			if err != nil {
				continue
			}
			field = direct[0]
		}
		visit(field, group)
	}
}
