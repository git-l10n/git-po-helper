package util

import (
	"regexp"
	"strconv"
	"strings"
)

// Offsets refer to bytes in the decoded PO field, including the initial %.
// A literal percent and GNU %m have no value argument.
type cDirective struct {
	start, end int
	typ        string
	position   int
}

var cConversion = regexp.MustCompile(`(?s)^(?:([0-9]+)\$)?[-+ #0']*[0-9]*(?:\.[0-9]*)?(hh|ll|[hlLqjztZ]|wf?(?:8|16|32|64))?(.?)`)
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
		position := 0
		if parts[1] != "" {
			n, err := strconv.Atoi(parts[1])
			if err != nil || n == 0 {
				return nil, ""
			}
			position = n
		}
		size, conv := parts[2], parts[3]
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
			if parts[0] != "%" && parts[0] != parts[1]+"$%" {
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
		dirs = append(dirs, cDirective{start: start, end: offset, typ: typ, position: position})
	}
	return dirs, ""
}

type cArguments struct {
	args     formatArguments
	implicit int
}

func (a *cArguments) add(position int, typ string) *argumentIssue {
	if len(a.args) != 0 && (position == 0) != (a.implicit != 0) {
		return &argumentIssue{reason: "mixed argument numbering", position: position}
	}
	if position == 0 {
		a.implicit++
		position = a.implicit
	}
	id := argumentID{position: position}
	if prev, ok := a.args[id]; ok && prev != typ {
		return &argumentIssue{reason: "conflicting argument types", position: position}
	}
	a.args[id] = typ
	return nil
}

func parseCArguments(value string) (formatArguments, *argumentIssue) {
	dirs, unknown := cDirectives(value)
	if unknown != "" {
		return nil, &argumentIssue{unsupported: unknown}
	}
	if dirs == nil {
		return nil, nil
	}
	a := cArguments{args: formatArguments{}}
	for _, d := range dirs {
		if d.typ != "" {
			if issue := a.add(d.position, d.typ); issue != nil {
				return nil, issue
			}
		}
	}
	// A dense set of N distinct positions contains 1..N. Never walk
	// or allocate up to an untrusted argument number.
	for i := 1; i <= len(a.args); i++ {
		if _, ok := a.args[argumentID{position: i}]; !ok {
			return nil, &argumentIssue{reason: "argument numbering gap", position: i}
		}
	}
	return a.args, nil
}
