package util

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestTranslationEscapedIdentity(t *testing.T) {
	literal := regressionCatalog(t, `msgid "a\\n"
msgstr "text"
`)
	newline := regressionCatalog(t, `msgid "a\n"
msgstr ""
`)
	if d := compareTranslations(literal.index, literal, newline); d.after.states[translationMissing] != 1 || d.removed != 1 || len(d.findings) != 0 {
		t.Fatal(d)
	}
	const source = "msgctxt \"a\\tb\"\nmsgid \"a\\\"b\\n\"\nmsgid_plural \"items\\n\"\n"
	m := regressionCatalog(t, regressionHeader+source+"msgstr[0] \"un\\n\"\nmsgstr[1] \"plusieurs\\n\"\n")
	h := regressionCatalog(t, regressionHeader+source+"msgstr[0] \"a\\\"b\\n\"\nmsgstr[1] \"items\\n\"\n")
	d := compareTranslations(m.index, m, h)
	if d.modified != 1 || len(d.findings) != 1 || d.findings[0].rule != "translation.now-source" ||
		!slices.Equal(d.findings[0].forms, []int{0, 1}) || d.review != "" || d.unavailable != "" {
		t.Fatal(d)
	}
}

func TestTranslationMatrix(t *testing.T) {
	const plural = `msgid "item"
msgid_plural "items"
msgstr[0] %q
msgstr[1] %q
`
	states := []string{"", "#, fuzzy\n" + fmt.Sprintf(plural, "a", "b"), fmt.Sprintf(plural, "", ""), fmt.Sprintf(plural, "a", ""), fmt.Sprintf(plural, "a", "b")}
	template := regressionCatalog(t, regressionHeader+states[4]).index
	for i, m := range states {
		for j, h := range states {
			d := compareTranslations(template, regressionCatalog(t, regressionHeader+m), regressionCatalog(t, regressionHeader+h))
			if d.matrix[i][j] != 1 || d.before.states[i] != 1 || d.after.states[j] != 1 ||
				(d.added == 1) != (i != 4 && j == 4) || (d.removed == 1) != (i == 4 && j != 4) ||
				(d.unchanged == 1) != (i == 4 && j == 4) || d.modified != 0 ||
				(len(d.findings) == 1) != (i == 4 && j > 0 && j < 4 || i == 3 && j == 2) {
				t.Errorf("%d -> %d: %+v", i, j, d)
			}
		}
	}
}

func TestTranslationPluralLoss(t *testing.T) {
	const plural = `msgid "item"
msgid_plural "items"
msgstr[0] %q
msgstr[1] %q
`
	for _, tc := range []struct {
		left, right, formula, rule string
		forms                      []int
		review                     bool
	}{
		{fmt.Sprintf(plural, "a", "b"), "#, fuzzy\n" + fmt.Sprintf(plural, "", ""), "n != 1", "translation.lost", []int{0, 1}, false},
		{fmt.Sprintf(plural, "a", ""), fmt.Sprintf(plural, "", "b"), "( n!=1 )", "translation.lost", []int{0}, false},
		{fmt.Sprintf(plural, "a", "b"), fmt.Sprintf(plural, "", "b"), "n>1", "", nil, true},
		{fmt.Sprintf(plural, "a", "b"), fmt.Sprintf(plural, "", ""), "n>1", "translation.lost", nil, true},
		{fmt.Sprintf(plural, "a", "b"), fmt.Sprintf(plural, "", "b"), "n/0", "", nil, true},
		{fmt.Sprintf(plural, "a", "b"), fmt.Sprintf(plural, "item", "items"), "n!=1", "translation.now-source", []int{0, 1}, false},
	} {
		m := regressionCatalog(t, regressionHeader+tc.left)
		h := regressionCatalog(t, strings.Replace(regressionHeader, "n != 1", tc.formula, 1)+tc.right)
		d := compareTranslations(m.index, m, h)
		var got translationChange
		if len(d.findings) > 0 {
			got = d.findings[0]
		}
		if len(d.findings) > 1 || got.rule != tc.rule || !slices.Equal(got.forms, tc.forms) || (d.review != "") != tc.review {
			t.Errorf("%+v: %+v", tc, d)
		}
	}
}

func TestTranslationChanges(t *testing.T) {
	for _, tc := range []struct {
		id, after          string
		modified, findings int
	}{
		{"hello", "\"hello\"", 1, 1}, {"Git", "\"Git\"", 1, 0}, {"hello", "\"bo\"\n\"n\"", 0, 0}, {"%d", "\"%s\"", 1, 0},
	} {
		source := fmt.Sprintf("msgid %q\nmsgstr ", tc.id)
		m := regressionCatalog(t, source+"\"bon\"")
		h := regressionCatalog(t, "# comment\n"+source+tc.after)
		d := compareTranslations(m.index, m, h)
		if d.modified != tc.modified || len(d.findings) != tc.findings {
			t.Fatalf("%+v: %+v", tc, d)
		}
	}
}

func TestTranslationBalancedTotals(t *testing.T) {
	var m, h strings.Builder
	for i := range 100 {
		write := func(buf *strings.Builder, fuzzy, empty bool) {
			if fuzzy {
				buf.WriteString("#, fuzzy\n")
			}
			text := "translated"
			if empty {
				text = ""
			}
			fmt.Fprintf(buf, "msgid \"message %d\"\nmsgstr %q\n\n", i, text)
		}
		write(&m, i >= 96, i >= 90 && i < 96)
		write(&h, i >= 96 || i == 1 || i == 2, i == 0 || i >= 93 && i < 96)
	}
	base := regressionCatalog(t, m.String())
	d := compareTranslations(base.index, base, regressionCatalog(t, h.String()))
	want := [translationUnknown][translationUnknown]int{
		translationComplete: {translationComplete: 87, translationEmpty: 1, translationFuzzy: 2},
		translationFuzzy:    {translationFuzzy: 4},
		translationEmpty:    {translationComplete: 3, translationEmpty: 3},
	}
	if d.matrix != want || d.added != 3 || d.removed != 3 || d.modified != 0 || d.unchanged != 87 ||
		d.lost != 1 || d.newFuzzy != 2 || d.nowSource != 0 || len(d.findings) != 3 ||
		d.findings[0].rule != "translation.lost" || d.findings[1].rule != "translation.new-fuzzy" {
		t.Fatal(d)
	}
	for i := range want {
		row, col := 0, 0
		for j := range want {
			row += d.matrix[i][j]
			col += d.matrix[j][i]
		}
		if d.before.states[i] != row || d.after.states[i] != col {
			t.Fatal(d)
		}
	}
}

func TestTranslationChangesOutsideTemplate(t *testing.T) {
	base := regressionCatalog(t, regressionHeader+`msgid "gone"
msgstr "old"

msgid "item"
msgstr "one"

msgid "extra"
msgstr "before"

msgid "same"
msgstr "same"

#~ msgid "obsolete"
#~ msgstr "ignore"
`)
	head := regressionCatalog(t, regressionHeader+`msgid "new"
msgstr "added"

msgid "item"
msgid_plural "items"
msgstr[0] "one"
msgstr[1] "many"

msgid "extra"
msgstr "after"

msgid "same"
msgstr "same"
`)
	template := regressionCatalog(t, "msgid \"new\"\nmsgstr \"\"\n")
	for _, idx := range []messageIndex{template.index, base.index, head.index} {
		d := compareTranslations(idx, base, head)
		if d.added != 2 || d.removed != 2 || d.modified != 1 || d.unchanged != 1 || len(d.findings) != 0 {
			t.Fatal(d)
		}
	}
}

func TestTranslationChangesUnknown(t *testing.T) {
	const plural = `msgid "item"
msgid_plural "items"
msgstr[0] "one"
msgstr[1] "many"
`
	known := regressionCatalog(t, regressionHeader+plural)
	unknown := regressionCatalog(t, plural)
	for _, d := range []translationDelta{
		compareTranslations(known.index, known, unknown),
		compareTranslations(known.index, unknown, known),
	} {
		if d.added+d.removed+d.modified+d.unchanged != 0 || d.unavailable == "" || d.review == "" {
			t.Fatal(d)
		}
	}
}
