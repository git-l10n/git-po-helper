package util

import (
	"regexp"
	"strconv"
	"strings"
)

const coreSuffix = " (core)"

type coreLocations struct {
	lines     map[int]int
	temporary *regexp.Regexp
}

type coreIdentity struct {
	messageKey
	hasPlural bool
	plural    string
}

func coreKey(e decodedPoEntry) coreIdentity {
	k := declarationKey("", e)
	return coreIdentity{messageKey{k.HasContext, k.Context, k.MsgID}, e.HasPlural, k.MsgIDPlural}
}

// Map only unchanged fields of unambiguous active entries. A msgmerge
// copy can reorder entries, wrap fields and reuse translations fuzzily.
func newCoreLocations(original, merged []byte, path string) *coreLocations {
	c := &coreLocations{make(map[int]int), regexp.MustCompile(regexp.QuoteMeta(path) + `(?::[0-9]+){0,2}:? ?`)}
	source, err := decodePoCatalog("", "", original)
	if err != nil {
		return c
	}
	target, err := decodePoCatalog("", "", merged)
	if err != nil {
		return c
	}
	byKey := make(map[coreIdentity][]decodedPoField)
	for _, e := range source {
		if e.Obsolete || !e.HasID {
			continue
		}
		key := coreKey(e)
		if _, seen := byKey[key]; seen {
			byKey[key] = nil
		} else {
			byKey[key] = e.Fields
		}
	}
	for _, e := range target {
		if e.Obsolete || !e.HasID {
			continue
		}
		fields := byKey[coreKey(e)]
		for _, dst := range e.Fields {
			line := 0
			for _, src := range fields {
				if src.Kind == dst.Kind && src.Index == dst.Index {
					if line != 0 || src.Value != dst.Value {
						line = 0
						break
					}
					line = src.FirstLine
				}
			}
			if line > 0 {
				for n := dst.FirstLine; n <= dst.LastLine; n++ {
					c.lines[n] = line
				}
			}
		}
	}
	return c
}

func (c *coreLocations) clean(text string) string {
	return strings.TrimSpace(c.temporary.ReplaceAllString(text, ""))
}

// Delay relocation until after native evidence is associated and split
// into header and body. Both operations depend on the copy's coordinates.
func (c *coreLocations) remap(findings *FormatFindings, entries []decodedPoEntry) {
	for i := range findings.items {
		f := &findings.items[i]
		line := f.FirstLine
		// Translation rules store entry bounds for native association.
		// Resolve the affected field before looking up its original line.
		if f.Phase == "translation" {
			line = translationFieldLine(*f, entries)
		}
		f.FirstLine = c.lines[line]
		f.LastLine = f.FirstLine
		if f.Rule == "msgfmt.header" {
			f.Reason = c.clean(f.Reason)
		}
		for j, detail := range f.NativeDetails {
			f.NativeDetails[j] = c.clean(detail)
		}
	}
}

func translationFieldLine(f FormatFinding, entries []decodedPoEntry) int {
	if f.EntryInstance < 1 || f.EntryInstance > len(entries) {
		return 0
	}
	kind, index := poLineMsgstr, ""
	switch {
	case f.Rule == "format.newline" && f.SourceField == "msgid_plural",
		f.Reason == "unsupported directive in msgid_plural":
		kind = poLineMsgidPlural
	case f.Reason == "unsupported directive in msgid":
		kind = poLineMsgid
	case f.HasForm:
		kind, index = poLineMsgstrN, strconv.Itoa(f.Form)
	}
	line := 0
	for _, field := range entries[f.EntryInstance-1].Fields {
		if field.Kind == kind && field.Index == index {
			if line != 0 {
				return 0
			}
			line = field.FirstLine
		}
	}
	return line
}
