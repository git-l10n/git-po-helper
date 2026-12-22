package util

import (
	"strings"
	"testing"
)

func TestEffectiveFlags(t *testing.T) {
	const mixed = "#, c-format\n#= fuzzy"
	const old = "0.14.4 0.15 0.16 0.17 0.18 0.19 0.21 0.22 0.23"
	const modern = "0.26 1.0"
	for _, tc := range []struct {
		minimum, flags, versions, checks string
		gap                              bool
	}{
		{"0.14", mixed, old + "|" + modern, "YF", false},
		{"0.20", mixed, "0.21 0.22 0.23|" + modern, "YF", true},
		{"0.24", mixed, modern, "F", true},
		{"0.14", "#, fuzzy, c-format", old + " " + modern, "F", false},
		{"0.14", "#= c-format", old + "|" + modern, "NY", false},
		{"1.1", "#, c-format", "", "Y", true},
		{"1.1", "#= c-format", "", "Y", true},
		{"1.1", "#= fuzzy, c-format", "", "F", true},
		{"1.1", "#, fuzzy, c-format", "", "F", true},
		{"1.1", mixed, "", "F", true},
		{"1.1", "#= fuzzy\n#, c-format", "", "F", true},
		{"1.1", "#= c-format\n#, fuzzy", "", "F", true},
		{"1.1", "#, fuzzy\n#= c-format", "", "F", true},
		{"1.1", "# = c-format", "", "N", true},
	} {
		c, err := NewFormatCoverage(tc.minimum)
		if err != nil {
			t.Fatal(err)
		}
		data := []byte(tc.flags + "\nmsgid \"Hello %s\"\nmsgstr \"Hello %d\"")
		entry := scanRawPoEntries("", "", data)[0]
		var versions []string
		var checks string
		for _, set := range entry.effectiveFlags(c) {
			versions = append(versions, strings.Join(set.versions, " "))
			switch {
			case set.checkTranslation("c-format"):
				checks += "Y"
			case set.fuzzy():
				checks += "F"
			default:
				checks += "N"
			}
		}
		if checks != tc.checks || strings.Join(versions, "|") != tc.versions || (c.TakeWarning() != "") != tc.gap || c.TakeWarning() != "" {
			t.Errorf("%+v: got %v %s", tc, versions, checks)
		}
		public, err := ParsePoEntries(data)
		if err != nil || public.Entries[0].Fuzzy != strings.Contains(tc.flags, "#, fuzzy") {
			t.Errorf("public fuzzy changed for %q", tc.flags)
		}
	}
}

func TestFlagLocations(t *testing.T) {
	data := []byte("#, c-format, c-format, possible-perl-format\n#=no-c-format, sh-format\n#, c-format, python-format\nmsgid \"a\"\nmsgstr \"b\"")
	entry := scanRawPoEntries("", "", data)[0]
	c, _ := NewFormatCoverage("0.14")
	sets := entry.effectiveFlags(c)
	if len(sets) != 2 || sets[0].conflict("c-format") || !sets[0].checkTranslation("c-format") {
		t.Fatal(sets)
	}
	f := sets[1]
	if !f.conflict("c-format") || f.checkTranslation("c-format") || !f.checkTranslation("perl-format") || !f.checkTranslation("sh-format") || len(f.lines) != 4 {
		t.Fatal(f)
	}
	if at := f.lines["c-format"]; len(at) != 2 || at[0].FirstLine != 1 || at[1].FirstLine != 3 || f.lines["no-c-format"][0].Kind != poLineFlagHashEq {
		t.Fatal(f)
	}
	entry.Obsolete = true
	if entry.effectiveFlags(c) != nil {
		t.Fatal("obsolete flags")
	}
}
