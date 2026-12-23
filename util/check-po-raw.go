package util

import "strings"

// rawPoLine retains one logical field or comment before literal decoding. Raw includes
// the keyword, original spacing, any trailing comment and physical breaks.
type rawPoLine struct {
	FirstLine, LastLine int
	Kind                poLineKind
	Raw                 string
	Index               string // original subscript for poLineMsgstrN, even if invalid
	column              int    // zero-based byte column on FirstLine
}

type rawPoEntry struct {
	Path, Revision                         string
	Instance, FirstLine, LastLine          int
	HasContext, HasID, HasPlural, Obsolete bool
	// Preserve comments, declarations and continuations in source order.
	// Never allocate a dense translation array from untrusted subscripts.
	Lines []rawPoLine
}

func classifyRawPoLine(raw string) (poLineKind, string, bool) {
	line := strings.TrimSpace(strings.ReplaceAll(raw, "\\\n", ""))
	obsolete := strings.HasPrefix(line, "#~") && !strings.HasPrefix(line, "#~|")
	if obsolete {
		line = strings.TrimSpace(line[2:])
	}
	// classifyPoLine expects a space after a bare keyword. Supply it
	// even for compact declarations and keywords without a value.
	keyword, _, _ := strings.Cut(line, `"`)
	kind := classifyPoLine(line)
	if kind == poLineUnknown {
		kind = classifyPoLine(strings.TrimSpace(keyword) + " ")
	}
	if rest, ok := strings.CutPrefix(line, "msgstr"); ok {
		if sub, ok := strings.CutPrefix(strings.TrimSpace(rest), "["); ok {
			index, _, _ := strings.Cut(sub, "]")
			return poLineMsgstrN, index, obsolete
		}
	}
	return kind, "", obsolete
}

// Split only after a closed literal. Adjacent literals and trailing comments
// stay attached to their field, even when they contain PO keywords.
func cutRawPoField(raw string) (string, string) {
	body := strings.TrimSpace(raw)
	offset := 0
	if strings.HasPrefix(body, "#~") && !strings.HasPrefix(body, "#~|") {
		offset = strings.IndexByte(raw, '#') + 2
	}
	quoted, escaped, closed := false, false, false
	for i := offset; i < len(raw); i++ {
		switch {
		case strings.HasPrefix(raw[i:], "\\\n"):
			i++
		case escaped:
			escaped = false
		case quoted && raw[i] == '\\':
			escaped = true
		case raw[i] == '"':
			quoted, closed = !quoted, quoted
		case !quoted && raw[i] == '#':
			return raw, ""
		case closed && strings.HasPrefix(raw[i:], "msg"):
			return raw[:i], raw[i:]
		}
	}
	return raw, ""
}

// scanRawPoEntries captures declaration presence independently of whether
// strict decoding succeeds. Blank lines need not separate entries and may
// even occur between literals of the same field.
func scanRawPoEntries(path, revision string, data []byte) []rawPoEntry {
	var entries []rawPoEntry
	var entry rawPoEntry
	var started bool
	finish := func() {
		if started {
			entry.Path, entry.Revision = path, revision
			entry.Instance = len(entries) + 1
			entries = append(entries, entry)
		}
		entry = rawPoEntry{}
		started = false
	}

	add := func(line rawPoLine, obsolete bool) {
		kind := line.Kind
		comment := kind >= poLineComment && kind <= poLineObsoletePrev
		newID := kind == poLineMsgid && (entry.HasID || !entry.HasContext)
		if started && (comment || kind == poLineMsgctxt || newID || obsolete != entry.Obsolete) {
			finish()
		}
		if len(entry.Lines) == 0 {
			entry.FirstLine = line.FirstLine
		}
		entry.LastLine = line.LastLine
		entry.Lines = append(entry.Lines, line)
		if !comment {
			started = true
			entry.Obsolete = obsolete
		}
		entry.HasContext = entry.HasContext || kind == poLineMsgctxt
		entry.HasID = entry.HasID || kind == poLineMsgid
		entry.HasPlural = entry.HasPlural || kind == poLineMsgidPlural
	}
	input := strings.ReplaceAll(string(data), "\r\n", "\n")
	first, last, start, end := 1, 0, 0, 0
	for physical := range strings.SplitAfterSeq(input, "\n") {
		last++
		end += len(physical)
		if end < len(input) && strings.HasSuffix(physical, "\\\n") {
			continue
		}
		raw := strings.TrimSuffix(input[start:end], "\n")
		obsolete := false
		column := 0
		for raw != "" {
			field, rest := cutRawPoField(raw)
			kind, index, marked := classifyRawPoLine(field)
			obsolete = obsolete || marked
			until := first + strings.Count(field, "\n")
			if kind != poLineBlank {
				add(rawPoLine{first, until, kind, field, index, column}, obsolete)
			}
			if until == first {
				column += len(field)
			} else {
				column = len(field) - strings.LastIndexByte(field, '\n') - 1
			}
			first, raw = until, rest
		}
		first, start = last+1, end
	}
	finish()
	return entries
}
