package util

import (
	"reflect"
	"strings"
	"testing"
)

func testFieldSpan(text, literal string) *typoSpan {
	at := strings.LastIndex(text, literal)
	return &typoSpan{at, at + len(literal)}
}

func TestTypoFieldOwnership(t *testing.T) {
	form := typoForm{locale: "fr", source: "git config --local checkout.defaultRemote",
		target: "git config --localx checkout.defaultRemotex"}
	config := typoField{rule: "config key", source: testFieldSpan(form.source, "checkout.defaultRemote"),
		target: testFieldSpan(form.target, "checkout.defaultRemotex")}
	option := typoField{rule: "config option", source: testFieldSpan(form.source, "--local"),
		target: testFieldSpan(form.target, "--localx")}
	child := func(typoForm) []typoField { return []typoField{config} }
	parent := func(typoForm) []typoField {
		alsoCompared := config
		alsoCompared.rule = "git command argument"
		return []typoField{option, alsoCompared}
	}
	got := evaluateTypoForm(form, false, child, parent)
	if len(got) != 2 || got[0].rule != config.rule || got[1].rule != option.rule {
		t.Fatalf("expected two independent field errors: %+v", got)
	}
	got = evaluateTypoForm(form, false, child)
	if len(got) != 3 || got[1].expected != "--local" || got[2].observed != "--localx" {
		t.Fatalf("unclaimed surrounding options: %+v", got)
	}
}

func TestUnpairedTypoFields(t *testing.T) {
	form := typoForm{locale: "fr", source: "--old", target: "--new"}
	src, dst := &typoSpan{0, 5}, &typoSpan{0, 5}
	legacy := evaluateTypoForm(form, false)
	for _, fields := range [][]typoField{
		{{rule: "option", target: dst}},
		{{rule: "option", source: src}, {rule: "option", target: dst}},
	} {
		if got := compareTypoFields(form, fields, legacy); !reflect.DeepEqual(got, legacy) {
			t.Errorf("unconfirmed pair suppressed evidence: %+v", got)
		}
	}
	got := compareTypoFields(form, []typoField{{rule: "option", source: src, missing: true}}, legacy)
	if len(got) != 2 || got[0].rule != "option" || got[0].target != nil ||
		got[1].observed != "--new" || got[1].reviewOverlap {
		t.Fatalf("confirmed missing must consume only its source: %+v", got)
	}
}

func TestRepeatedMultibyteField(t *testing.T) {
	form := typoForm{locale: "bg", source: "--mode=ok --mode=ok", target: "„--mode=ok“ и „--mode=bad“"}
	src := testFieldSpan(form.source, "ok")
	dst := testFieldSpan(form.target, "bad")
	field := typoField{rule: "mode value", source: src, target: dst}
	got := evaluateTypoForm(form, false, func(typoForm) []typoField { return []typoField{field, field} })
	if len(got) != 1 || got[0].expected != "ok" || got[0].observed != "bad" ||
		*got[0].source != *src || *got[0].target != *dst {
		t.Fatalf("wrong field after quotation normalization: %+v", got)
	}

	// An unmatched occurrence or a non-invertible normalization prevents
	// the entire set diagnostic from being explained by this one field.
	for _, candidates := range [][]*typoSpan{{}, {nil, dst}, {{0, 2}, dst}} {
		old := typoFinding{rule: "keep-word", observed: "bad", occurrences: candidates}
		got = compareTypoFields(form, []typoField{field}, []typoFinding{old})
		if len(got) != 2 || !got[1].reviewOverlap {
			t.Fatalf("unresolved token requires review: %+v", got)
		}
	}
}

func TestRepeatedFieldWithActiveRules(t *testing.T) {
	form := typoForm{locale: "bg",
		source: "Use --show-current-patch=diff or --show-current-patch=diff",
		target: "Изберете „--show-current-patch=diff“ или „--show-current-patch=diffx“"}
	got := evaluateTypoForm(form, false, activeTypoFieldRules...)
	if len(got) != 1 {
		t.Fatalf("expected one finding for the second example: %+v", got)
	}
	f := got[0]
	if f.rule != "--show-current-patch value" || f.expected != "diff" || f.observed != "diffx" ||
		f.source == nil || *f.source != *testFieldSpan(form.source, "diff") ||
		f.target == nil || *f.target != *testFieldSpan(form.target, "diffx") {
		t.Fatalf("unexpected original byte ranges or diagnostic: %+v", f)
	}
}

func TestUnrelatedCompoundTypo(t *testing.T) {
	form := typoForm{source: "--mode=ok", target: "--mood=bad"}
	field := typoField{rule: "mode value", source: testFieldSpan(form.source, "ok"),
		target: testFieldSpan(form.target, "bad")}
	got := evaluateTypoForm(form, false, func(typoForm) []typoField { return []typoField{field} })
	if len(got) != 3 || !got[1].reviewOverlap || !got[2].reviewOverlap {
		t.Fatalf("a value claim also hid a changed option name: %+v", got)
	}
	option := typoField{rule: "option", source: testFieldSpan(form.source, "--mode"),
		target: testFieldSpan(form.target, "--mood")}
	got = evaluateTypoForm(form, false, func(typoForm) []typoField { return []typoField{field, option} })
	if len(got) != 2 || got[0].rule != field.rule || got[1].rule != option.rule {
		t.Fatalf("both changed fields together explain the compound token: %+v", got)
	}
	// One source token paired with fields in two target examples remains ambiguous.
	form.target = "--mood=bad --mood=bad"
	field.target = testFieldSpan(form.target, "bad")
	got = evaluateTypoForm(form, false, func(typoForm) []typoField { return []typoField{field, option} })
	if len(got) != 4 || !got[2].reviewOverlap || !got[3].reviewOverlap {
		t.Fatalf("inconsistent pairing hid a legacy diagnostic: %+v", got)
	}
}

func TestUnlocatableFieldOverlap(t *testing.T) {
	form := typoForm{source: "--good", target: "--baXd"}
	target := originalText(form.target).replace("X", "")
	legacy := findMismatchedVariables("fr", originalText(form.source), target)
	field := typoField{rule: "option", source: testFieldSpan(form.source, "--good"),
		target: testFieldSpan(form.target, "--baXd")}
	got := compareTypoFields(form, []typoField{field}, legacy)
	if len(got) != 2 || got[1].observed != "--bad" || got[1].target != nil || !got[1].reviewOverlap {
		t.Fatalf("lost unmappable legacy error: %+v", got)
	}
	if !strings.Contains(strings.Join(groupTypoFindings(form, got).legacyMessages(), "\n"), "field overlap needs review: --bad") {
		t.Fatal("review status missing from report")
	}
}
