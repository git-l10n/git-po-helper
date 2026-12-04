package util

import "testing"

func TestConfigCommandInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("pt_PT", "git config fetch.showForcedUpdates false",
		"git config fetch.showForcedUpdates true")
	if len(msgs) != 4 || msgs[0] != `fetch.showForcedUpdates value: expected "false", found "true"` {
		t.Fatalf("expected the reversed boolean to be reported once: %q", msgs)
	}
}

func TestConfigCommandFields(t *testing.T) {
	for _, tc := range []struct {
		source, target string
		errors         int
	}{
		{"git config pull.rebase false", "git config pull.rebase faux", 1},
		{"git config pull.ff only", "git config pull.ff 'only'", 0},
		{"git config pull.ff only", "git config pull.ff <value>", 0},
		{"git config pull.ff only\ngit config pull.ff true", "git config pull.ff", 0},
		{"git config pull.ff only\ngit config pull.ff", "git config pull.ff", 0},
		{"Try ‘git config set advice.ignoredHook false’.", "运行「git config set advice.ignoredHook 假」。", 1},
		{"git config pull.ff only\ngit config pull.rebase true", "git config pull.rebase only\ngit config pull.ff true", 2},
		{"git config pull.ff only # note\ngit config pull.rebase true", "git config pull.rebase true\ngit config pull.ff only # 注释", 0},
		{"git config pull.rebase true\ngit config pull.rebase false", "git config pull.rebase vrai\ngit config pull.rebase faux", 0},
		{"git config user.name Jane", "git config user.name 娟", 0},
		{"git config user.name true", "git config user.name vrai", 0},
		{"git config imap.host <host>", "git config imap.host <hôte>", 0},
		{"git config --get-all pull.ff true", "git config --get-all pull.ff vrai", 0},
		{"git config advice.ignoredHook true/path", "git config advice.ignoredHook vrai/path", 0},
		{"ungit config pull.ff only", "ungit config pull.ff seulement", 0},
	} {
		form := typoForm{source: tc.source, target: tc.target}
		got := compareTypoFields(form, configCommandFields(form), nil)
		if len(got) != tc.errors {
			t.Errorf("%q -> %q: got %+v, want %d findings", tc.source, tc.target, got, tc.errors)
		}
	}
}

func TestConfigCommandMissingValue(t *testing.T) {
	form := typoForm{locale: "fr", source: "git config pull.ff only", target: "git config pull.ff"}
	got := evaluateTypoForm(form, false, configCommandFields)
	if len(got) != 1 || got[0].expected != "only" || got[0].observed != "" || got[0].target != nil {
		t.Fatalf("expected one missing literal value, got %+v", got)
	}
}

func TestConfigCommandKeyAndOption(t *testing.T) {
	form := typoForm{locale: "fr", source: "git config set --global advice.ignoredHook false",
		target: "git config set --globale advice.ignoredHooks false"}
	got := evaluateTypoForm(form, false, configCommandFields)
	if len(got) != 2 || got[0].expected != "advice.ignoredHook" || got[0].observed != "advice.ignoredHooks" ||
		got[1].expected != "--global" || got[1].observed != "--globale" {
		t.Fatalf("expected separate key and option findings, got %+v", got)
	}
}
