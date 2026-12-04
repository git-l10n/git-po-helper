//go:build typo_variable
// +build typo_variable

package util

import "testing"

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
