package util

import (
	"reflect"
	"testing"
)

func TestPairTypoExamples(t *testing.T) {
	field := func(kind, key, value string) typoExample {
		return typoExample{kind, []string{key, value}, []string{key}}
	}
	a := field("example", "first", "one")
	b := field("example", "second", "two")
	c := field("example", "first", "changed")
	d := field("other", "first", "one")
	for _, test := range []struct {
		name           string
		source, target []typoExample
		want           []examplePair
	}{
		{"reordered", []typoExample{a, b}, []typoExample{b, a}, []examplePair{{1, false}, {0, false}}},
		{"exact before anchored", []typoExample{c, a}, []typoExample{a, c}, []examplePair{{1, false}, {0, false}}},
		{"changed occurrence", []typoExample{a, a}, []typoExample{c, a}, []examplePair{{1, false}, {0, false}}},
		{"one copy removed", []typoExample{a, a}, []typoExample{a}, []examplePair{{0, false}, {-1, false}}},
		{"competing translations", []typoExample{a}, []typoExample{c, c}, []examplePair{{-1, true}}},
		{"competing sources", []typoExample{a, a}, []typoExample{c}, []examplePair{{-1, true}, {-1, true}}},
		{"distinct kinds", []typoExample{a}, []typoExample{d}, []examplePair{{-1, false}}},
		{"unrelated", []typoExample{a}, []typoExample{b}, []examplePair{{-1, false}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := pairTypoExamples(test.source, test.target); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("got %+v, want %+v", got, test.want)
			}
		})
	}
}
