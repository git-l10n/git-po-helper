package util

import (
	"regexp"
	"strings"
)

// Offsets refer to bytes in the decoded PO field, including the initial %.
// A literal percent and GNU %m have no value argument.
type cDirective struct {
	start, end int
	typ        string
}

var cConversion = regexp.MustCompile(`(?s)^[-+ #0']*[0-9]*(?:\.[0-9]*)?(hh|ll|[hlLqjztZ]|wf?(?:8|16|32|64))?(.?)`)
var cIntegerMacro = regexp.MustCompile(`^<PRI([diouxX])((?:FAST|LEAST)?(?:8|16|32|64)|MAX|PTR)>`)

// Return nil for malformed syntax and the unsupported spelling for an
// unknown conversion. Neither result provides a partial argument list.
func cDirectives(value string) ([]cDirective, string) {
	dirs := []cDirective{}
	for offset := 0; offset < len(value); {
		i := strings.IndexByte(value[offset:], '%')
		if i < 0 {
			break
		}
		start := offset + i
		parts := cConversion.FindStringSubmatch(value[start+1:])
		offset = start + 1 + len(parts[0])
		size, conv := parts[1], parts[2]
		if conv == "<" && size == "" {
			macro := cIntegerMacro.FindStringSubmatch(value[offset-1:])
			if macro == nil {
				return nil, ""
			}
			offset += len(macro[0]) - 1
			conv, size = macro[1], macro[2]
		}
		switch size {
		case "Z":
			size = "z"
		case "L", "q":
			size = "ll"
		case "MAX":
			size = "j"
		default:
			if strings.HasPrefix(size, "wf") {
				size = "FAST" + size[2:]
			} else if strings.HasPrefix(size, "w") {
				size = "LEAST" + size[1:]
			}
		}
		var typ string
		switch conv {
		case "":
			return nil, ""
		case "%":
			if offset-start != 2 {
				return nil, ""
			}
		case "m":
		case "d", "i":
			typ = "%" + size + "d"
		case "o", "u", "x", "X", "b":
			typ = "%" + size + "u"
		case "n":
			typ = "%" + size + "n"
		case "p":
			typ = "%p"
		case "c", "s":
			if size != "" && size != "l" {
				return nil, ""
			}
			typ = "%" + size + conv
		case "C", "S":
			typ = "%l" + strings.ToLower(conv)
		case "a", "A", "e", "E", "f", "F", "g", "G":
			switch size {
			case "":
				typ = "%f"
			case "ll":
				typ = "%Lf"
			default:
				return nil, ""
			}
		default:
			return nil, value[start:offset]
		}
		dirs = append(dirs, cDirective{start: start, end: offset, typ: typ})
	}
	return dirs, ""
}
