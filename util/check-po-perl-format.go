package util

import (
	"regexp"
	"strconv"
	"strings"
)

type perlArgument struct {
	position int
	typ      string
}

const perlStar = `\*(?:[1-9][0-9]*\$)?`

var perlConversion = regexp.MustCompile(`(?s)^(?:([1-9][0-9]*)\$)?[-+ #0]*` +
	`(?:(` + perlStar + `)?(v))?` +
	`(?:(` + perlStar + `)|(?:[1-9][0-9]*)?)(?:\.(?:(` + perlStar + `)|[0-9]*))?` +
	`(ll|I32|I64|[hlLqIV])?(.?)`)

// Keep repeated references. Explicit positions do not advance the implicit
// counter, even when the two kinds of numbering occur in one directive.
// Return nil for malformed input and include the spelling for unknown syntax.
func perlArguments(value string) ([]perlArgument, string) {
	args := []perlArgument{}
	next := 1
	for {
		_, tail, found := strings.Cut(value, "%")
		if !found {
			return args, ""
		}
		m := perlConversion.FindStringSubmatch(tail)
		value = tail[len(m[0]):]
		size, conv := m[6], m[7]
		switch size {
		case "I32":
			size = ""
		case "q", "L", "I64":
			size = "ll"
		}
		var typ string
		switch conv {
		case "", "$", "*", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
			return nil, ""
		case "%":
		case "s", "c", "p":
			typ = "%" + conv
		case "n":
			typ = "%" + size + "n"
		case "d", "i":
			typ = "%" + size + "d"
		case "o", "x", "X", "b", "u":
			typ = "%" + size + "u"
		case "D":
			typ = "%Vd"
		case "O", "U":
			typ = "%Vu"
		case "e", "E", "f", "F", "g", "G":
			if size == "h" || size == "l" {
				return nil, ""
			}
			typ = "%" + size + "f"
		default:
			return nil, "%" + m[0]
		}

		// GNU gettext counts the optional vector separator and vector
		// before dynamic width and precision. Scalar values come last.
		add := func(ref, kind string) bool {
			if kind == "" {
				return true
			}
			number := strings.TrimSuffix(strings.TrimPrefix(ref, "*"), "$")
			pos := next
			if number == "" {
				next++
			} else {
				n, err := strconv.Atoi(number)
				if err != nil {
					return false
				}
				pos = n
			}
			args = append(args, perlArgument{pos, kind})
			return true
		}
		if m[3] != "" {
			if (m[2] != "" && !add(m[2], "%v")) || !add(m[1], "%v") {
				return nil, ""
			}
			typ = ""
		}
		for _, star := range m[4:6] {
			if star != "" && !add(star, "%d") {
				return nil, ""
			}
		}
		if !add(m[1], typ) {
			return nil, ""
		}
	}
}

func parsePerlArguments(value string) (formatArguments, *argumentIssue) {
	refs, unknown := perlArguments(value)
	if unknown != "" {
		return nil, &argumentIssue{unsupported: unknown}
	}
	if refs == nil {
		return nil, nil
	}

	// Perl allows gaps and mixed numbering. Reusing a position is
	// valid only if every reference, including stars, agrees on its type.
	args := formatArguments{}
	for _, ref := range refs {
		id := argumentID{position: ref.position}
		if prev, ok := args[id]; ok && prev != ref.typ {
			return nil, &argumentIssue{reason: "conflicting argument types", position: ref.position}
		}
		args[id] = ref.typ
	}
	return args, nil
}
