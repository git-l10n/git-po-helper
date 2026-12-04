//go:build typo_format_atom
// +build typo_format_atom

package util

import "testing"

func TestFormatAtomFields(t *testing.T) {
	for _, tc := range []struct {
		src, dst, expected, observed string
	}{
		{"expected %%(trailers:key=<value>)", "attendu %%(trailers:clé=<valeur>)", "key", "clé"},
		{"%%(color:red)", "%%(color:rouge)", "red", "rouge"},
		{"%%(color:<color>)", "%%(color:<颜色>)", "", ""},
		{"%%(color:<color>)", "%%(color=<couleur>)", ":", "="},
		{"%%(color:<color>)", "%%(color=<rouge>) ou %%(color=<vert>)", "", ""},
		{"%%(color=<color>)", "%%(color:<couleur>)", "", ""},
		{"%%(align:<width>,<position>)", "%%(align:ШИРОЧИНА,ПОЗИЦИЯ)", "", ""},
		{"%%(color:<color>)", "%%(couleur:<couleur>)", "color", "couleur"},
		{"%%(align:<width>,<position>)", "%%(align:<largeur>=<position>)", ",", "="},
		{"%%(trailers:key=<value>)", "%%(trailers)", ":key=<value>", ""},
		{"%%(then)", "%%(then:extra)", "%%(then)", "%%(then:extra)"},
		{"%%(color:red)", "%(color:red)", "%%", "%"},
		{"%s: %%(color:%s)", "%%(color:%2$s) : %1$s", "", ""},
		{"%s: %%(color:%s)", "%%(color:%1$s) : %2$s", "%s", "%1$s"},
		{"%%(else) and %%(then)", "%%(then) ou %%(else)", "", ""},
		{"then use a color: %s", "%1$s est une couleur", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst, entry: &GettextEntry{Comments: []string{"#, c-format"}}}
		got := compareTypoFields(form, formatAtomFields(form), nil)
		if tc.expected == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.expected || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
	form := typoForm{source: "%(color:red)", target: "%(color:rouge)"}
	if got := compareTypoFields(form, formatAtomFields(form), nil); len(got) != 1 || got[0].expected != "red" {
		t.Fatalf("literal atom without c-format flag: %+v", got)
	}
}
