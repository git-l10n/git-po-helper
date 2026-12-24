package util

import "strings"

type headerOrigin uint8

const (
	headerUnknown headerOrigin = iota
	headerOriginal
	headerRecovered
)

type headerDeclaration struct {
	name, value string
	first, last int
}

type headerEvidence struct {
	origin        headerOrigin
	msgid, msgstr int // Physical lines for duplicate headers and missing fields.
	fields        []headerDeclaration
	pending       strings.Builder
	first, last   int
}

func (h *headerEvidence) finish() {
	if name, value, ok := strings.Cut(h.pending.String(), ":"); ok {
		h.fields = append(h.fields, headerDeclaration{name, value, h.first, h.last})
	}
	h.pending.Reset()
}

func (h *headerEvidence) lookup(key string) []headerDeclaration {
	var found []headerDeclaration
	for _, f := range h.fields {
		if len(f.name) == len(key) && strings.EqualFold(f.name, key) {
			found = append(found, f)
		}
	}
	return found
}

// Verify the entire original string before using normalized declarations.
func (e *decodedPoEntry) verifyHeader() {
	if e.Header == nil || e.Evidence == nil {
		return
	}
	lines := append([]rawPoLine(nil), e.Lines...)
	for i, line := range lines {
		before, _, comment := strings.Cut(line.Raw, "#")
		if line.Kind == poLineMsgstr && comment && strings.TrimSpace(before) == "msgstr" {
			lines[i].Raw = before
		}
	}
	var h *headerEvidence
	fields, err := (rawPoEntry{Lines: lines}).decodeWithEvidence(&h)
	if err == nil && h != nil && fields[1].Value == e.Fields[1].Value {
		h.origin = headerRecovered
		e.Evidence = h
	}
}
