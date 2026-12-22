package util

import (
	"reflect"
	"testing"
)

func TestCDirectives(t *testing.T) {
	for _, tc := range []struct {
		value string
		types []string
	}{
		{"plain", []string{}},
		{"%zu%%%ld%lli%m", []string{"%zu", "", "%ld", "%lld", ""}},
		{"%+08.3i%#x%hho%hd%jn%tp", []string{"%d", "%u", "%hhu", "%hd", "%jn", "%p"}},
		{"%.s%lc%S%g%LA", []string{"%s", "%lc", "%ls", "%f", "%Lf"}},
		{"%<PRIuMAX>%04<PRIx32>%<PRIdPTR>", []string{"%ju", "%32u", "%PTRd"}},
		{"%w16u%wf8d%qd%Zu", []string{"%LEAST16u", "%FAST8d", "%lld", "%zu"}},
	} {
		dirs, unknown := cDirectives(tc.value)
		if dirs == nil || unknown != "" || len(dirs) != len(tc.types) {
			t.Fatalf("%q: %+v %q", tc.value, dirs, unknown)
		}
		for i, d := range dirs {
			if d.typ != tc.types[i] {
				t.Errorf("%q: directive %d = %q, want %q", tc.value, i, d.typ, tc.types[i])
			}
		}
	}
	got, _ := cDirectives("文%% %zu%d")
	if !reflect.DeepEqual(got, []cDirective{{3, 5, "", 0}, {6, 9, "%zu", 0}, {9, 11, "%d", 0}}) {
		t.Error(got)
	}
}

func TestCUnusableSource(t *testing.T) {
	for value, want := range map[string]string{
		"%d%": "", "%hs": "", "%1%": "", "%<PRIu>": "", "%d %08Q %Y": "%08Q", "%文": "%文",
	} {
		if got, unknown := cDirectives(value); got != nil || unknown != want {
			t.Errorf("%q: %+v %q", value, got, unknown)
		}
	}
}

func TestCArgumentPositions(t *testing.T) {
	c, _ := NewFormatCoverage("1.1")
	p := argumentParsers{"c": parseCArguments}
	for _, tc := range []struct {
		value, reason string
		position      int
	}{
		{"%2$d %1$s", "", 0},
		{"%2$i %% %01$s %2$d", "", 0},
		{"%1$m%s %08d", "", 0},
		{"%1$% %2$d %1$s", "", 0},
		{"%1$% %2$s %1$s", "type", 2},
		{"%2$s %1$s", "type", 2},
		{"%1$s %3$d", "argument numbering gap", 2},
		{"%2147483647$s", "argument numbering gap", 1},
		{"%1$s %d", "mixed argument numbering", 0},
		{"%s %2$d", "mixed argument numbering", 2},
		{"%1$s %1$d", "conflicting argument types", 1},
		{"%0$s", "invalid msgstr", 0},
		{"%9999999999999999999999$s", "invalid msgstr", 0},
	} {
		data := "#, c-format\n" + `msgid "%s %d" msgstr "` + tc.value + `"`
		a := (msgfmtResult{status: CheckPassed}).assessPo("fr.po", "", []byte(data), nil, func(entries []decodedPoEntry, out *FormatFindings) {
			p.check("fr", c, entries, pluralDistribution{}, out)
		})
		got := a.findings.items
		if tc.reason == "" {
			if len(got) != 0 || a.status != CheckPassed {
				t.Errorf("%q: %+v", tc.value, got)
			}
		} else if len(got) != 1 || a.status != CheckFailed || got[0].Reason != tc.reason || got[0].Argument != tc.position {
			t.Errorf("%q: %+v", tc.value, got)
		}
	}
}
