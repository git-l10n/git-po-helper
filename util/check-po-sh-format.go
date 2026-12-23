package util

import (
	"regexp"
	"strings"
)

var shellFormatName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*")

// GNU sh-format treats every dollar in the decoded PO string as a
// variable introducer, even after a backslash or inside quotes. A
// malformed reference invalidates the entire argument set.
func parseShellArguments(value string) (formatArguments, *argumentIssue) {
	args := formatArguments{}
	for {
		_, rest, ok := strings.Cut(value, "$")
		if !ok {
			return args, nil
		}
		rest, braced := strings.CutPrefix(rest, "{")
		name := shellFormatName.FindString(rest)
		if name == "" {
			return nil, nil
		}
		value = rest[len(name):]
		if braced {
			value, ok = strings.CutPrefix(value, "}")
			if !ok {
				return nil, nil
			}
		}
		args[argumentID{variable: name}] = "variable"
	}
}
