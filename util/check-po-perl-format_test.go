package util

import (
	"reflect"
	"testing"
)

// Cases checked against GNU msgfmt --check-format with perl-format.
// C rejects mixed numbering and lacks the vector flag and %D/%O/%U.
func TestPerlArguments(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  []perlArgument
	}{
		{"plain %% %5% %1$%", []perlArgument{}},
		{"%2$d %s %2$i %% %d", []perlArgument{{2, "%d"}, {1, "%s"}, {2, "%d"}, {2, "%d"}}},
		{"%D%O%U%Vd", []perlArgument{{1, "%Vd"}, {2, "%Vu"}, {3, "%Vu"}, {4, "%Vd"}}},
		{"%hs%lc%hp%ln", []perlArgument{{1, "%s"}, {2, "%c"}, {3, "%p"}, {4, "%ln"}}},
		{"%I32d%I64x%qf%Vg", []perlArgument{{1, "%d"}, {2, "%llu"}, {3, "%llf"}, {4, "%Vf"}}},
		{"%3$*1$.*2$s", []perlArgument{{1, "%d"}, {2, "%d"}, {3, "%s"}}},
		{"%*2$s%.*f", []perlArgument{{2, "%d"}, {1, "%s"}, {2, "%d"}, {3, "%f"}}},
		{"%*v*.*X", []perlArgument{{1, "%v"}, {2, "%v"}, {3, "%d"}, {4, "%d"}}},
		{"%3$*1$v*2$d", []perlArgument{{1, "%v"}, {3, "%v"}, {2, "%d"}}},
		{"%#0v5.2d%*%", []perlArgument{{1, "%v"}, {2, "%d"}}},
	} {
		got, unknown := perlArguments(tc.value)
		if unknown != "" || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %v %q, want %v", tc.value, got, unknown, tc.want)
		}
	}
}

func TestPerlUnusableSource(t *testing.T) {
	for value, want := range map[string]string{
		"%d%": "", "%0$s": "", "%01$s": "", "%*2d": "", "%lf": "",
		"%999999999999999999999$s": "", "%d %08Q %Y": "%08Q",
		"%m": "%m", "%a": "%a", "%v文": "%v文",
	} {
		if got, unknown := perlArguments(value); got != nil || unknown != want {
			t.Errorf("%q: %v %q", value, got, unknown)
		}
	}
}
