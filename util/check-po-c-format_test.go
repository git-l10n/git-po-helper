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
	if !reflect.DeepEqual(got, []cDirective{{3, 5, ""}, {6, 9, "%zu"}, {9, 11, "%d"}}) {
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
