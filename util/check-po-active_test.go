package util

import (
	"strings"
	"testing"
)

func TestActiveCatalogControls(t *testing.T) {
	for _, tc := range []struct{ lang, src, dst, finding string }{
		{"fr", "--fixed-value only applies with --value=<pattern>", "--fixed-value ne s'applique qu'avec --value=<motif>.", ""},
		{"af", "--fixed-value only applies with --value=<pattern>", "--fixed-value is slegs van toepassing saam met --value=<patroon>.", ""},
		{"fr", "git log --value=<pattern>", "git log --value=<motif>.", "mismatched patterns"},
		{"fr", "Use '--value=<pattern>'", "Utiliser '--value=<motif>.'", "mismatched patterns"},
	} {
		msgs, ok := checkTyposInPoEntry(tc.lang, tc.src, tc.dst)
		if ok != (tc.finding == "") || !ok && !strings.Contains(strings.Join(msgs, "\n"), tc.finding) {
			t.Errorf("%q -> %q: %v", tc.src, tc.dst, msgs)
		}
	}
}
