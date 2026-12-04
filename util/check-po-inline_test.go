package util

import "testing"

func TestInlineConfigInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("fr", "Use checkout.defaultRemote=origin.",
		"Utilisez checkout.defaultRemote=origine.")
	if len(msgs) != 4 || msgs[0] != `checkout.defaultRemote value: expected "origin", found "origine"` {
		t.Fatalf("missing inline assignment diagnostic: %q", msgs)
	}
}

func TestInlineConfigCandidate(t *testing.T) {
	for _, tc := range []struct {
		source, target string
		errors         int
	}{
		{"Use checkout.defaultRemote=origin.", "设为 checkout.defaultRemote=源。", 1},
		{"git -c pull.ff=only fetch", "git -c pull.ff=seulement fetch", 1},
		{"push.recurseSubmodules=only; checkout.defaultRemote=origin",
			"checkout.defaultRemote=only，push.recurseSubmodules=origin。", 2},
		{"push.recurseSubmodules=only; checkout.defaultRemote=origin",
			"checkout.defaultRemote=origin，push.recurseSubmodules=only。", 0},
		{"git -c pull.ff=VALUE", "git -c pull.ff=VALEUR", 0},
		{"git -c pull.ff=<value>", "git -c pull.ff=<valeur>", 0},
		{"origin of the setting", "origine du paramètre", 0},
		{"example.com=foo", "example.com=bar", 0},
		{"%s.checkout.defaultRemote=origin", "%s.checkout.defaultRemote=bad", 0},
		{"checkout.defaultRemote=origin/topic", "checkout.defaultRemote=origin", 0},
		{"checkout.defaultRemote=origin", "checkout.defaultRemote='origin'", 0},
		{"checkout.defaultRemote=origin checkout.defaultRemote=upstream", "checkout.defaultRemote=", 0},
		{"checkout.defaultRemote=origin checkout.defaultRemote=upstream",
			"checkout.defaultRemote=amont checkout.defaultRemote=origine", 0},
	} {
		form := typoForm{source: tc.source, target: tc.target}
		got := compareTypoFields(form, inlineConfigFields(form), nil)
		if len(got) != tc.errors {
			t.Errorf("%q -> %q: got %+v, want %d findings", tc.source, tc.target, got, tc.errors)
		}
	}
}

func TestInlineConfigMissingValue(t *testing.T) {
	form := typoForm{source: "checkout.defaultRemote=origin", target: "checkout.defaultRemote="}
	got := compareTypoFields(form, inlineConfigFields(form), nil)
	if len(got) != 1 || got[0].rule != "checkout.defaultRemote value" ||
		got[0].expected != "origin" || got[0].observed != "" || got[0].target != nil {
		t.Fatalf("expected one missing origin value, got %+v", got)
	}
}
