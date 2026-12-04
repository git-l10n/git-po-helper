package util

import "testing"

func TestVariableInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("fr", "$HOME not set", "$HOM non défini")
	if len(msgs) != 4 || msgs[0] != `shell-variable: expected "$HOME", found "$HOM"` {
		t.Fatalf("expected a single variable diagnostic: %q", msgs)
	}
}

func TestVariableFields(t *testing.T) {
	for _, tc := range []struct{ src, dst, expected, observed string }{
		{"Trying simple merge with $pretty_name", "融合 ${pretty_name}", "", ""},
		{"Trying simple merge with $pretty_name", "融合 $prettyname", "$pretty_name", "$prettyname"},
		{"echo ${name}suffix", "echo $namesuffix", "${name}", "$namesuffix"},
		{"echo ${name}/suffix", "echo $name/suffix", "", ""},
		{"echo ${name}", "echo ${name", "}", ""},
		{"echo ${name} ${name}", "echo ${name", "", ""},
		{"echo ${name}", "echo ${name:-", "", ""},
		{"$name and $PATH", "${PATH} puis ${name}", "", ""},
		{"$foo and $bar", "$x et $y", "", ""},
		{"check GIT_ATTR_SOURCE", "vérifier GIT_ATTR_SORCE", "GIT_ATTR_SOURCE", "GIT_ATTR_SORCE"},
		{"Support for <GIT_DIR>/info/grafts is deprecated", "Wsparcie dla <KATALOG_GITA>/info/grafts jest przestarzałe", "", ""},
		{"check <GIT_DIR>/info/grafts", "sprawdź <GIT_KATALOG>/info/grafts", "", ""},
		{"check GIT_DIR and <GIT_DIR>/info/grafts", "sprawdź GIT_DR i <GIT_KATALOG>/info/grafts", "GIT_DIR", "GIT_DR"},
		{"set $PATH (%s)", "régler ${PATH} (%1$s)", "", ""},
		{"value %1$s", "valeur %1$d", "", ""},
		{"literal \\$branch", "littéral $other", "", ""},
		{"use ${name:-default}", "utiliser ${autre:-valeur}", "", ""},
		{"see GIT_EXAMPLE", "voir GIT_EXEMPLE", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, variableFields(form), nil)
		if tc.expected == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.expected || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}
