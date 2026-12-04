package util

import (
	"strings"
	"testing"
)

func TestDefaultDynamicConfigCheck(t *testing.T) {
	po := &GettextPO{Entries: []GettextEntry{{
		Comments: []string{"#, c-format"},
		MsgID:    "Bad branch.%s.mergeoptions string: %s",
		MsgStr:   []string{"Valeur %2$s pour branch.%1$s.mergeoptions"},
	}}}
	if msgs, ok := checkTyposInPo("fr", po); !ok {
		t.Fatalf("valid argument reorder: %v", msgs)
	}
	po.Entries[0].MsgStr[0] = "Valeur %1$s pour branch.%2$s.mergeoptions"
	msgs, ok := checkTyposInPo("fr", po)
	if ok || !strings.Contains(strings.Join(msgs, "\n"), `dynamic config subsection: expected "%s", found "%2$s"`) {
		t.Fatalf("missed changed branch argument: %v", msgs)
	}
}

func TestDynamicConfigKeys(t *testing.T) {
	const key = "remote.%s.followRemoteHEAD"
	for _, tc := range []struct {
		source, target string
		want           int
	}{
		{key, "distant.%s.followRemoteHEAD", 1},
		{key, "remote.%s.followDifferentHEAD", 1},
		{key, "remote.origin.followRemoteHEAD", 1},
		{key, "remote..followRemoteHEAD", 1},
		{"branch.%s.merge and " + key, key + " 和 branch.%s.merge", 0},
		{"branch.%s.merge and branch.%s.rebase", "branch.%s.a 和 branch.%s.b", 0},
		{"%s follows the remote", "le distant suit %s", 0},
		{"https://host/" + key, "https://host/remote.%s.example", 0},
	} {
		form := typoForm{source: tc.source, target: tc.target}
		got := compareTypoFields(form, dynamicConfigFields(form), nil)
		if len(got) != tc.want {
			t.Errorf("%q -> %q: got %+v, want %d", tc.source, tc.target, got, tc.want)
		}
	}
}

func TestDynamicConfigFormatArgument(t *testing.T) {
	for _, tc := range []struct {
		source, target string
		want           int
	}{
		{"remote.%1$s.followRemoteHEAD for %2$s", "remote.%2$s.followRemoteHEAD for %1$s", 1},
		{"remote.%s.followRemoteHEAD for %s", "%2$s «remote.%1$s.followRemoteHEAD»", 0},
		{"remote.%s.followRemoteHEAD for %s", "%s «remote.%s.followRemoteHEAD»", 1},
		{"%% %d remote.%s.followRemoteHEAD", "remote.%2$s.followRemoteHEAD %1$d %%", 0},
		{"%*s remote.%s.followRemoteHEAD", "remote.%3$s.followRemoteHEAD %2$*1$s", 0},
	} {
		form := typoForm{source: tc.source, target: tc.target, entry: &GettextEntry{Comments: []string{"#, fuzzy, c-format"}}}
		got := compareTypoFields(form, dynamicConfigFields(form), nil)
		if len(got) != tc.want {
			t.Errorf("%q -> %q: got %+v, want %d", tc.source, tc.target, got, tc.want)
		}
	}
}

func TestDynamicConfigLegacyOverlap(t *testing.T) {
	const key = "remote.%s.followRemoteHEAD"
	const changed = "remote.%s.followHEAD"
	form := typoForm{locale: "fr", source: key + " then " + key, target: key + " puis " + changed,
		entry: &GettextEntry{Comments: []string{"#, c-format"}}}
	got := evaluateTypoForm(form, false, dynamicConfigFields)
	if len(got) != 1 || got[0].rule != "dynamic config variable" ||
		got[0].source.start != len(form.source)-len("followRemoteHEAD") ||
		got[0].target.start != len(form.target)-len("followHEAD") {
		t.Fatalf("wrong diagnostic for the second key: %+v", got)
	}
	for _, tc := range []struct{ src, dst string }{
		// The extra token outside the parsed key has no paired variable.
		{form.source, form.target + " s.followHEAD"},
		// Different bindings and unpaired examples cannot prove ownership.
		{key + " %s", "%s " + changed},
		{key, "distant.%s.followHEAD"},
	} {
		form.source, form.target = tc.src, tc.dst
		found := false
		for _, f := range evaluateTypoForm(form, false, dynamicConfigFields) {
			found = found || f.rule == "keep-word" && f.observed == "s.followHEAD"
		}
		if !found {
			t.Errorf("lost legacy finding for %q -> %q", tc.src, tc.dst)
		}
	}
}
