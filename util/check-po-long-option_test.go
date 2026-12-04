package util

import "testing"

func TestLongOptionInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("fr", "git push --recurse-submodules=on-demand",
		"git push --recurse-submodules=on-demond")
	if len(msgs) != 4 || msgs[0] != `--recurse-submodules value: expected "on-demand", found "on-demond"` {
		t.Fatalf("expected a single diagnostic for the changed option value: %q", msgs)
	}
}

func TestLongOptionValues(t *testing.T) {
	for _, tc := range []struct{ locale, src, dst, want, got string }{
		{"fr", "git am --show-current-patch=diff", "git am --show-current-patch=diffusion", "diff", "diffusion"},
		{"fr", "git push --recurse-submodules=on-demand", "git push --recurse-submodules=on-demnad", "on-demand", "on-demnad"},
		{"fr", "--show-current-patch=diff", "--show-current-patch=", "diff", ""},
		{"fr", "--show-current-patch=diff", "--show-current-patch='diff'", "", ""},
		{"fr", `"git am --show-current-patch=diff"`, `"git am --show-current-patch=diff:extra"`, "diff", "diff:extra"},
		{"fr", `"git am --show-current-patch=diff"`, "«git am --show-current-patch=diff.extra --quiet»", "diff", "diff.extra"},
		{"fr", `"git am --show-current-patch=diff"`, "«git am --show-current-patch=diff»: voir la suite", "", ""},
		{"fr", "--show-current-patch=diff", "--show-current-patch=diff: voir la suite", "", ""},
		{"fr", "diff on-demand", "différence sur demande", "", ""},
		{"fr", "--show-current-patch=<mode>", "--show-current-patch=<choix>", "", ""},
		{"fr", "--recurse-submodules=only --recurse-submodules=on-demand", "--recurse-submodules=on-demand --recurse-submodules=only", "", ""},
		{"bg", "only --filter=blob:limit=<n>", "само „--filter=blob:limit=БРОЙ“", "", ""},
		{"fr", "--filter=blob:limit=<n>", "--filter=blob:limit=БРОЙ", "<n>", "БРОЙ"},
		{"bg", "--filter=blob:limit=10", "„--filter=blob:limit=БРОЙ“", "10", "БРОЙ"},
		{"bg", "--filter=blob:limit=<n>", "--filter=blob:limit=", "<n>", ""},
		{"bg", "--filter=blob:limit=<n>:limit size", "--filter=blob:limit=БРОЙ: ограничение", "", ""},
		{"bg", "--filter=blob:limit=<n>", "„--filter=blob:limit=БРОЙ:грешка“", "<n>", "БРОЙ:грешка"},
		{"bg", "--filter=blob:limit=<n> --filter=blob:limit=10", "--filter=blob:limit=БРОЙ --filter=blob:limit=БРОЙ", "10", "БРОЙ"},
	} {
		form := typoForm{locale: tc.locale, source: tc.src, target: tc.dst}
		got := compareTypoFields(form, longOptionFields(form), nil)
		if tc.want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.want || got[0].observed != tc.got {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}
