package util

import (
	"errors"
	"math"
)

var errPluralZero = errors.New("division or remainder by zero in plural expression")

const maxPluralSteps = 256

// eval simulates unsigned long at the target width. Each visited node
// costs one step, so skipped branches consume none of the sample budget.
func (e *pluralExpr) eval(n uint64, width int) (uint64, error) {
	if width != 32 && width != 64 {
		return 0, errPluralUnsupported
	}
	mask := uint64(math.MaxUint64) >> (64 - width)
	steps := maxPluralSteps
	return e.evaluate(n&mask, mask, &steps)
}

func pluralBool(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

func (e *pluralExpr) evaluate(n, mask uint64, steps *int) (uint64, error) {
	if *steps == 0 {
		return 0, errPluralLimit
	}
	*steps--
	switch e.kind {
	case "number":
		return e.value & mask, nil
	case "n":
		return n, nil
	}
	a, err := e.args[0].evaluate(n, mask, steps)
	if err != nil {
		return 0, err
	}
	switch e.kind {
	case "!":
		return pluralBool(a == 0), nil
	case "?":
		if a != 0 {
			return e.args[1].evaluate(n, mask, steps)
		}
		return e.args[2].evaluate(n, mask, steps)
	case "&&":
		if a == 0 {
			return 0, nil
		}
	case "||":
		if a != 0 {
			return 1, nil
		}
	}

	b, err := e.args[1].evaluate(n, mask, steps)
	if err != nil {
		return 0, err
	}
	switch e.kind {
	case "&&", "||":
		return pluralBool(b != 0), nil
	case "+":
		return (a + b) & mask, nil
	case "-":
		return (a - b) & mask, nil
	case "*":
		return (a * b) & mask, nil
	case "/", "%":
		if b == 0 {
			return 0, errPluralZero
		}
		if e.kind == "/" {
			return a / b, nil
		}
		return a % b, nil
	case "<":
		return pluralBool(a < b), nil
	case "<=":
		return pluralBool(a <= b), nil
	case ">":
		return pluralBool(a > b), nil
	case ">=":
		return pluralBool(a >= b), nil
	case "==":
		return pluralBool(a == b), nil
	case "!=":
		return pluralBool(a != b), nil
	default:
		return 0, errPluralUnsupported
	}
}
