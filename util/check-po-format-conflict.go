package util

import (
	"regexp"
	"strconv"
	"strings"
)

// Never guess argument positions following an unknown directive.
func hasFormatConflict(entry *GettextEntry) bool {
	if !entry.hasCFormatFlag() {
		return false
	}
	source, conflict := formatTypes(entry.MsgID)
	if source == nil || conflict {
		return false
	}
	if entry.MsgIDPlural != "" {
		// A plural translation may legitimately omit singular arguments.
		// Only compare positions for which both originals agree.
		plural, conflict := formatTypes(entry.MsgIDPlural)
		if plural == nil || conflict {
			return false
		}
		for pos, kind := range source {
			if plural[pos] != kind {
				delete(source, pos)
			}
		}
	}
	for _, value := range entry.MsgStr {
		if value == "" {
			continue
		}
		translation, conflict := formatTypes(value)
		if translation == nil {
			continue
		}
		// With contiguous positions, equal counts imply equal sets.
		if conflict || (entry.MsgIDPlural == "" && len(source) != len(translation)) {
			return true
		}
		for pos, kind := range translation {
			if expected, ok := source[pos]; ok && expected != kind {
				return true
			}
		}
	}
	return false
}

var formatDirective = regexp.MustCompile(`^%(?:([1-9][0-9]*)\$)?[-+ #0']*([0-9]*|\*(?:[1-9][0-9]*\$)?)(?:\.([0-9]*|\*(?:[1-9][0-9]*\$)?))?(hh|ll|[hljztL]?)([diouxXeEfFgGaAcspn])`)

// A nil map means unsupported syntax. The bool reports inconsistent
// argument numbering or types within a recognized format string.
func formatTypes(value string) (map[int]string, bool) {
	args := make(map[int]string)
	conflict := false
	next := 1
	maxExplicit := 0
	record := func(index, kind string) bool {
		pos := next
		if index == "" {
			next++
		} else {
			var err error
			pos, err = strconv.Atoi(index)
			if err != nil {
				return false
			}
			if pos > maxExplicit {
				maxExplicit = pos
			}
		}
		if old, ok := args[pos]; ok && old != kind {
			conflict = true
		}
		args[pos] = kind
		return true
	}
	for {
		i := strings.IndexByte(value, '%')
		if i < 0 {
			// Explicit arguments must cover 1..maxExplicit, without
			// consuming any implicit positions (including star operands).
			mixedOrGap := maxExplicit > 0 && (next != 1 || maxExplicit != len(args))
			return args, conflict || mixedOrGap
		}
		value = value[i:]
		if strings.HasPrefix(value, "%%") {
			value = value[2:]
			continue
		}
		m := formatDirective.FindStringSubmatch(value)
		if m == nil {
			return nil, false
		}
		for _, width := range m[2:4] {
			if strings.HasPrefix(width, "*") && !record(strings.TrimSuffix(width[1:], "$"), "d") {
				return nil, false
			}
		}
		kind := m[5]
		switch kind {
		case "i":
			kind = "d"
		case "x", "X", "o":
			kind = "u"
		case "a", "A", "e", "E", "F", "g", "G":
			kind = "f"
		}
		length := m[4]
		if length == "L" && (kind == "d" || kind == "u") {
			length = "ll"
		}
		if !record(m[1], length+kind) {
			return nil, false
		}
		value = value[len(m[0]):]
	}
}
