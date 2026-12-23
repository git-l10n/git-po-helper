package util

import (
	"fmt"
	"strconv"
	"strings"
)

type poRecoveryKey struct {
	context, id          string
	hasContext, obsolete bool
}

type poRecoveryEntry struct {
	key     poRecoveryKey
	source  []decodedPoField
	forms   []rawPoLine
	offsets []int
	indices []int
}

// Decode the source independently. Only translation values may come from
// the copy. Never infer an identity or a missing declaration from msgcat.
func recoveryEntry(e rawPoEntry) (poRecoveryEntry, bool) {
	var r poRecoveryEntry
	start := len(e.Lines)
	for i, line := range e.Lines {
		switch line.Kind {
		case poLineMsgstr, poLineMsgstrN:
			if start == len(e.Lines) {
				start = i
			}
			r.forms = append(r.forms, line)
			r.offsets = append(r.offsets, i)
		case poLineQuotedString:
			if start < i {
				r.forms[len(r.forms)-1].LastLine = line.LastLine
			}
		default:
			if start < i {
				return r, false
			}
		}
	}
	r.offsets = append(r.offsets, len(e.Lines))
	e.Lines = e.Lines[:start]
	fields, err := e.decodedFields()
	if err != nil || len(fields) == 0 || len(r.forms) == 0 {
		return r, false
	}
	r.source = fields
	r.key.obsolete = e.Obsolete
	if fields[0].Kind == poLineMsgctxt {
		r.key.hasContext, r.key.context = true, fields[0].Value
		fields = fields[1:]
	}
	if len(fields) == 0 || fields[0].Kind != poLineMsgid {
		return r, false
	}
	r.key.id = fields[0].Value
	if len(fields) == 1 {
		r.indices = []int{0}
		return r, len(r.forms) == 1 && r.forms[0].Kind == poLineMsgstr
	}
	if len(fields) != 2 || fields[1].Kind != poLineMsgidPlural {
		return r, false
	}
	seen := make([]bool, len(r.forms))
	for _, line := range r.forms {
		if !strings.Contains(strings.ReplaceAll(line.Raw, "\\\n", ""), "["+line.Index+"]") {
			return r, false
		}
		index := strings.TrimSpace(line.Index)
		n, err := strconv.ParseUint(index, 10, 64)
		if line.Kind != poLineMsgstrN || err != nil || n >= uint64(len(seen)) || seen[n] {
			return r, false
		}
		seen[n] = true
		r.indices = append(r.indices, int(n))
	}
	return r, true
}

func recoverPoEntries(original, normalized []decodedPoEntry) error {
	if len(original) != len(normalized) {
		return fmt.Errorf("msgcat changed the number of entries")
	}
	copies := make(map[poRecoveryKey]decodedPoEntry, len(normalized))
	for _, entry := range normalized {
		r, ok := recoveryEntry(entry.rawPoEntry)
		if _, exists := copies[r.key]; !ok || exists || entry.DecodeErr != nil {
			return fmt.Errorf("ambiguous msgcat entry at copy line %d", entry.FirstLine)
		}
		values := make([]decodedPoField, len(r.forms))
		for i, n := range r.indices {
			values[n] = entry.Fields[len(r.source)+i]
		}
		entry.Fields = append(r.source, values...)
		copies[r.key] = entry
	}
	recovered := make([][]decodedPoField, len(original))
	for i, entry := range original {
		r, ok := recoveryEntry(entry.rawPoEntry)
		match, found := copies[r.key]
		if !ok || !found || entry.HasPlural != match.HasPlural || len(r.source)+len(r.forms) != len(match.Fields) ||
			entry.HasPlural && r.source[len(r.source)-1].Value != match.Fields[len(r.source)-1].Value {
			return fmt.Errorf("cannot match msgcat entry at original line %d", entry.FirstLine)
		}
		delete(copies, r.key)
		if entry.DecodeErr == nil {
			continue
		}
		fields := r.source
		for j, n := range r.indices {
			form := rawPoEntry{Lines: entry.Lines[r.offsets[j]:r.offsets[j+1]]}
			if direct, err := form.decodedFields(); err == nil {
				fields = append(fields, direct[0])
			} else {
				fields = append(fields, decodedPoField{r.forms[j], match.Fields[len(r.source)+n].Value})
			}
		}
		recovered[i] = fields
	}
	// Wait until the whole mapping is unique before accepting any repairs.
	for i := range original {
		if original[i].DecodeErr != nil {
			original[i].Fields, original[i].DecodeErr = recovered[i], nil
			original[i].decodeHeader()
			original[i].verifyHeader()
		}
	}
	return nil
}
