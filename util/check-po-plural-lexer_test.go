package util

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestPluralOperators(t *testing.T) {
	for _, tc := range []struct{ expr, kinds string }{
		{"!(n!=1) ? n : 0", "! ( n != number ) ? n : number"},
		{"n*2/3%4+5-6", "n * number / number % number + number - number"},
		{"n<1||n>=2&&n==3", "n < number || n >= number && n == number"},
		{"n<=0\t||n>1", "n <= number || n > number"},
	} {
		tokens, err := lexPlural(tc.expr)
		var kinds []string
		for _, token := range tokens {
			kinds = append(kinds, token.kind)
		}
		if err != nil || strings.Join(kinds, " ") != tc.kinds {
			t.Errorf("%q: got %v, %v", tc.expr, tokens, err)
		}
	}
}

func TestPluralLexBounds(t *testing.T) {
	for _, tc := range []struct {
		expr  string
		value uint64
	}{
		{"00008", 8},
		{"4294967295", math.MaxUint32},
		{"4294967296", math.MaxUint32 + 1},
		{"18446744073709551615", math.MaxUint64},
		{strings.Repeat("0", maxPluralBytes), 0},
	} {
		tokens, err := lexPlural(tc.expr)
		if err != nil || !slices.Equal(tokens, []pluralToken{{kind: "number", value: tc.value}}) {
			t.Errorf("%q: got %v, %v", tc.expr, tokens, err)
		}
	}
	full := strings.Repeat("!", maxPluralTokens-1) + "n"
	if tokens, err := lexPlural(full + " "); err != nil || len(tokens) != maxPluralTokens {
		t.Errorf("at token limit: got %d tokens, %v", len(tokens), err)
	}
	for _, tc := range []struct {
		expr string
		want error
	}{
		{" \t", errPluralSyntax},
		{"n=1", errPluralSyntax},
		{"n&1", errPluralSyntax},
		{"n|1", errPluralSyntax},
		{"n^2", errPluralSyntax},
		{"N", errPluralSyntax},
		{"１", errPluralSyntax},
		{"n\x00", errPluralSyntax},
		{"18446744073709551616", errPluralUnsupported},
		{"!" + full, errPluralLimit},
		{strings.Repeat(" ", maxPluralBytes) + "n", errPluralLimit},
	} {
		if tokens, err := lexPlural(tc.expr); tokens != nil || err != tc.want {
			t.Errorf("%q: got %v, %v, want %v", tc.expr, tokens, err, tc.want)
		}
	}
}
