package util

import (
	"os"
	"strings"
	"testing"
)

func TestActiveCatalogControls(t *testing.T) {
	for _, tc := range []struct{ lang, src, dst, finding string }{
		{"fr", "--fixed-value only applies with --value=<pattern>", "--fixed-value ne s'applique qu'avec --value=<motif>.", ""},
		{"af", "--fixed-value only applies with --value=<pattern>", "--fixed-value is slegs van toepassing saam met --value=<patroon>.", ""},
		{"fr", "git log --value=<pattern>", "git log --value=<motif>.", "mismatched patterns"},
		{"fr", "Use '--value=<pattern>'", "Utiliser '--value=<motif>.'", "mismatched patterns"},
		{"fr", "git fsck [--[no-]references] [--strict] [<object>...]", "git fsck [--strict] [--references | --no-references] [<objet>...]", ""},
		{"sv", "git describe [--all] [--tags]", "git describe [--all] [--tag]", ""},
		{"fr", "git config list [--includes]", "git config --list [--includes]", ""},
		{"ca", "git notes add [--[no-]separator] [<object>] [-e]", "git notes add [--[no-]separator] [<objecte>]", "git short option or separator"},
		{"id", "git refs verify [--strict] [--verbose]", "git refs verify [--strict] [---verbose]", "usage option"},
		{"ko", "accept refs that update .git/shallow", ".git/shallow를 업데이트하는 레퍼런스 허용", ""},
		{"fr", "git refs exists <ref>", "git refs exists <référence>", ""},
		{"fr", "git write-tree failed to write a tree", "git write-tree a échoué à écrire un arbre", ""},
		{"fr", "git bisect (bad|new|<term-new>) [<rev>]", "git bisect (new | bad | <terme-nouveau>) [<rév>]", ""},
		{"fr", "git history split <commit> [--update-refs=(branches|head)]", "git history split <objet> [--update-refs=(head|branches)]", ""},
		{"ga", "'%s/HEAD' points to '%s'", "Is é '%2$s' ceann scríbe '%1$s/HEAD'", ""},
		{"fr", "git notes [--ref <notes-ref>] copy", "git notes [--ref=<réf>] copy", ""},
		{"sv", "synonym for --dirstat=files,<a>,<b>...", "synonym för --dirstat=files,<ett>,<två>...", ""},
	} {
		msgs, ok := checkTyposInPoEntry(tc.lang, tc.src, tc.dst)
		if ok != (tc.finding == "") || !ok && !strings.Contains(strings.Join(msgs, "\n"), tc.finding) {
			t.Errorf("%q -> %q: %v", tc.src, tc.dst, msgs)
		}
	}
}

// Replay the release translations through the default entry point. Require
// the field diagnosis before the msgid/msgstr excerpts; an unrelated warning
// elsewhere in the same message must not turn a missed field into a pass.
func TestActiveReleaseFields(t *testing.T) {
	data, err := os.ReadFile("../test/typo-eval/reviews/active-catalogs-v2.56.0.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")[1:]
	if len(rows) != 37 {
		t.Fatalf("expected 37 audited entries, got %d", len(rows))
	}
	for _, row := range rows {
		cols := strings.Split(row, "\t")
		if len(cols) != 6 {
			t.Fatalf("invalid ledger row: %q", row)
		}
		msgs, ok := checkTyposInPoEntry(cols[0], cols[1], cols[4])
		got := false
		for _, msg := range msgs {
			if strings.HasPrefix(msg, ">> msgid:") {
				break
			}
			if strings.HasPrefix(msg, cols[5]) {
				got = true
			}
		}
		if ok || !got {
			t.Errorf("%s %q: wanted %q; got %v", cols[0], cols[2], cols[5], msgs)
		}
	}
}
