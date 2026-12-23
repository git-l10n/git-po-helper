package util

import "testing"

func TestPluralRange(t *testing.T) {
	c, err := NewFormatCoverage("0.14")
	if err != nil {
		t.Fatal(err)
	}
	flags := func(line string) []poFlagSet {
		data := []byte(line + "\nmsgid \"a\"\nmsgstr \"b\"")
		return scanRawPoEntries("", "", data)[0].effectiveFlags(c)
	}
	sets := flags("#, c-format\n#= range: 1..2")
	if len(sets) != 2 || sets[0].pluralRange().valid || sets[1].pluralRange() != (pluralRange{1, 2, true}) {
		t.Fatalf("unexpected version ranges: %+v", sets)
	}
	d := checkPluralFormula("n != 1", "2", FormatFindingKey{}, nil, new(FormatFindings))
	for _, tc := range []struct {
		flag          string
		valid, strict bool
	}{
		{"", false, true},
		{"range: 1..1", true, false},
		{"range: 1..2", true, false},
		{"range: 2..3", true, true},
		{"range: 0..2", true, true},
		{"range: 18446744073709551615..18446744073709551615", true, false},
		{"range: 18446744073709551614..18446744073709551615", true, true},
		{"range: 1..18446744073709551616", false, true},
		{"range: 2..1", false, true},
		{"range: -1..0", false, true},
		{"range:1..2", false, true},
		{"range: 1..2x", false, true},
		{"range: 1..2, range: 2..3", false, true},
	} {
		r := flags("#, c-format, " + tc.flag)[0].pluralRange()
		got, known := d.restricted(r, 2).strict(1, 2)
		if r.valid != tc.valid || !known || got != tc.strict {
			t.Errorf("%q: range=%+v known=%v strict=%v", tc.flag, r, known, got)
		}
	}
}

func TestRestrictedDistribution(t *testing.T) {
	const start = 2000
	r := pluralRange{start, ^uint64(0), true}
	dist := func(expr string) pluralDistribution {
		return checkPluralFormula(expr, "2", FormatFindingKey{}, nil, new(FormatFindings))
	}
	d := dist("n < 100 || n == 2000 || n >= 3000")
	view := d.restricted(r, 2)
	if view.limited[0] != 999 || view.limited[1] != 2 || d.limited != nil {
		t.Fatalf("bad inclusive window: %+v", view)
	}
	if strict, known := d.restricted(pluralRange{1, 1, true}, 1).strict(0, 1); !known || !strict {
		t.Fatal("relaxed a single form")
	}
	for _, expr := range []string{"n == 2000 ? 1/0 : 0", "n == 2000 ? 2 : 0", "n == 2000 ? 4294967296 : 0"} {
		d := dist(expr)
		if _, ok := d.restricted(r, 2).strict(0, 2); ok || !d.known {
			t.Errorf("%s: uncertain range must stay local", expr)
		}
	}
}
