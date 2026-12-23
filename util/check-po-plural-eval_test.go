package util

import (
	"math"
	"testing"
)

func TestPluralEval(t *testing.T) {
	for _, tc := range []struct {
		expr  string
		n     uint64
		width int
		want  uint64
		err   error
	}{
		{"0-1", 0, 32, math.MaxUint32, nil},
		{"0-1", 0, 64, math.MaxUint64, nil},
		{"(0-1)>0", 0, 64, 1, nil},
		{"(4294967295+1)/2", 0, 32, 0, nil},
		{"(4294967295+1)/2", 0, 64, 2147483648, nil},
		{"18446744073709551615+1", 0, 64, 0, nil},
		{"4294967296*4294967296", 0, 64, 0, nil},
		{"65536*65536==0", 0, 32, 1, nil},
		{"!n", 1 << 32, 32, 1, nil},
		{"1/4294967296", 0, 32, 0, errPluralZero},
		{"n && 8/n", 0, 64, 0, nil},
		{"n && 8/n", 2, 64, 1, nil},
		{"n || 8%0", 2, 32, 1, nil},
		{"n || 8%0", 0, 32, 0, errPluralZero},
		{"(1/n)||1", 0, 64, 0, errPluralZero},
		{"n<2?0:n<=4?n%3:1/0", 4, 64, 1, nil},
		{"n<2?0:n<=4?n%3:1/0", 5, 64, 0, errPluralZero},
		{"n>=1 && n!=2 ? 1/0 : 3", 2, 32, 3, nil},
		{"n", 1, 16, 0, errPluralUnsupported},
	} {
		e, err := parsePlural(tc.expr)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.eval(tc.n, tc.width)
		if got != tc.want || err != tc.err {
			t.Errorf("%s (n=%d, %d bits): got %d, %v, want %d, %v", tc.expr, tc.n, tc.width, got, err, tc.want, tc.err)
		}
	}
}

func TestPluralEvalBudget(t *testing.T) {
	tree := "1"
	for nodes := 1; nodes < maxPluralSteps-1; nodes = nodes*2 + 1 {
		tree = "(" + tree + "+" + tree + ")"
	}
	for expr, want := range map[string]error{
		"!" + tree:   nil,
		"!!" + tree:  errPluralLimit,
		"0&&" + tree: nil,
		"1&&" + tree: errPluralLimit,
	} {
		e, err := parsePlural(expr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.eval(0, 64); err != want {
			t.Errorf("%.10s: got %v, want %v", expr, err, want)
		}
	}
}
