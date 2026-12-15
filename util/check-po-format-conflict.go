package util

import (
	"regexp"
	"strconv"
	"strings"
)

// Only a mismatch at the same argument position corroborates a type
// conflict. Never guess the positions following an unknown directive.
func hasFormatConflict(entry *GettextEntry) bool {
	if !entry.hasCFormatFlag() || entryHasFuzzyFlag(entry.Comments) {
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
		translation, conflict := formatTypes(value)
		if conflict {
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

// A nil map means unsupported syntax. The bool reports incompatible
// uses of the same argument within a recognized format string.
func formatTypes(value string) (map[int]string, bool) {
	args := make(map[int]string)
	conflict := false
	next := 1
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
			return args, conflict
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
