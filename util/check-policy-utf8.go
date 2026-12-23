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
		number := 0
		for line := range bytes.Lines(data) {
			number++
			if utf8.Valid(line) {
				continue
			}
			for column := 0; column < len(line); {
				r, size := utf8.DecodeRune(line[column:])
				if r == utf8.RuneError && size == 1 {
					message := fmt.Sprintf("invalid UTF-8 at byte column %d", column+1)
					issues = append(issues, headerIssue{"encoding.raw", "file", message, number, number, log.ErrorLevel})
					break
				}
				column += size
			}
		}
	}
	for _, entry := range entries {
		if !entry.Obsolete {
			issues = append(issues, gitTranslationUTF8(entry)...)
		}
	}
	return issues
}

func gitTranslationUTF8(entry decodedPoEntry) []headerIssue {
	var issues []headerIssue
	fields := entry.Fields
	for lines := entry.Lines; len(lines) > 0; {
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
		if entry.DecodeErr == nil {
			field, fields = fields[0], fields[1:]
		}
		if line.Kind != poLineMsgstr && line.Kind != poLineMsgstrN {
			continue
		}
		if entry.DecodeErr != nil {
			// One malformed form must not hide a decodable sibling.
			direct, err := (rawPoEntry{Lines: group}).decodedFields()
			if err != nil {
				continue
			}
			field = direct[0]
		}
		// Only errors introduced by escapes need another diagnostic.
		// Invalid trailing comments are independent of the literal.
		if utf8.ValidString(field.Value) || slices.ContainsFunc(group, func(l rawPoLine) bool {
			return invalidLiteralBytes(l.Raw, "UTF-8")
		}) {
			continue
		}
		name := "msgstr"
		if field.Kind == poLineMsgstrN {
			name += "[" + field.Index + "]"
		}
		issues = append(issues, headerIssue{"encoding.translation", name,
			"invalid UTF-8 after decoding PO escapes", field.FirstLine, field.LastLine, log.ErrorLevel})
	}
	return issues
}
