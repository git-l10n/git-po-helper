package util

import (
	"errors"
	"math"
	"strings"
)

const (
	maxPluralBytes  = 4096
	maxPluralTokens = 1024
)

var (
	errPluralSyntax      = errors.New("invalid plural expression")
	errPluralLimit       = errors.New("plural expression exceeds analysis limits")
	errPluralUnsupported = errors.New("unsupported plural expression")
)

type pluralToken struct {
	kind  string // "number", "n" or the operator spelling
	value uint64
}

// lexPlural takes the expression between "plural=" and its field terminator.
// Only syntax errors establish invalid input. In particular, do not assume
// how the target parsed a literal wider than either supported word size.
func lexPlural(expr string) ([]pluralToken, error) {
	if len(expr) > maxPluralBytes {
		return nil, errPluralLimit
	}
	var tokens []pluralToken
	for {
		expr = strings.TrimLeft(expr, " \t")
		if expr == "" {
			if len(tokens) == 0 {
				return nil, errPluralSyntax
			}
			return tokens, nil
		}
		if len(tokens) == maxPluralTokens {
			return nil, errPluralLimit
		}

		if expr[0] >= '0' && expr[0] <= '9' {
			var n uint64
			for len(expr) > 0 && expr[0] >= '0' && expr[0] <= '9' {
				digit := uint64(expr[0] - '0')
				if n > (math.MaxUint64-digit)/10 {
					return nil, errPluralUnsupported
				}
				n = n*10 + digit
				expr = expr[1:]
			}
			tokens = append(tokens, pluralToken{kind: "number", value: n})
			continue
		}

		size := 1
		if len(expr) >= 2 {
			switch expr[:2] {
			case "==", "!=", "<=", ">=", "&&", "||":
				size = 2
			}
		}
		if size == 1 && !strings.Contains("n()!*/%+-<>?:", expr[:1]) {
			return nil, errPluralSyntax
		}
		tokens = append(tokens, pluralToken{kind: expr[:size]})
		expr = expr[size:]
	}
}
