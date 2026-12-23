package util

import (
	"strings"
	"testing"
)

const regressionHeader = "msgid \"\"\nmsgstr \"Plural-Forms: nplurals=2; plural=n != 1;\\n\"\n\n"

func regressionCatalog(t *testing.T, data string) *translationCatalog {
	t.Helper()
	po, err := parseCatalog([]byte(data), true, true)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := indexMessages(po.Entries)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := decodePoCatalog("po/fr.po", "", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	c, err := newTranslationCatalog(idx, entries)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRegressionStates(t *testing.T) {
	c := regressionCatalog(t, regressionHeader+`msgid "one"
msgid_plural "many"
msgstr[0] ""
msgstr[1] "deux"

msgctxt ""
msgid "word"
msgstr " "

#, fuzzy
msgid "old"
msgstr ""

msgid "empty"
msgstr ""

#~ msgid "gone"
#~ msgstr "parti"

msgid "wrapped"
msgstr "a\n"
"b"
`)
	ctx := ""
	for _, tc := range []struct {
		id, plural string
		context    *string
		want       translationState
	}{
		{"one", "many", nil, translationPartial}, {"one", "other", nil, translationMissing},
		{"one", "", nil, translationMissing}, {"word", "", nil, translationMissing},
		{"word", "", &ctx, translationComplete}, {"old", "", nil, translationFuzzy},
		{"empty", "", nil, translationEmpty}, {"gone", "", nil, translationMissing},
		{"wrapped", "", nil, translationComplete},
	} {
		got, v := c.state(GettextEntry{MsgID: tc.id, MsgIDPlural: tc.plural, MsgCtxt: tc.context})
		if got != tc.want || tc.id == "wrapped" && v.forms[0] != "a\nb" {
			t.Errorf("%s: %v %+v", tc.id, got, v)
		}
	}
	if len(c.index.entries) != 5 || !c.distribution.known {
		t.Fatal("unexpected catalog")
	}
	if _, err := indexMessages(append(c.index.entries, c.index.entries[0])); err == nil {
		t.Fatal("accepted duplicate")
	}
}

func TestRegressionInvalidIndex(t *testing.T) {
	data := regressionHeader + `msgid "one"
msgid_plural "many"
msgstr[0] "a"
msgstr[1] "b"
`
	c := regressionCatalog(t, data)
	raw, _ := decodePoCatalog("", "", []byte(strings.Replace(data, "[1]", "[2]", 1)))
	c, err := newTranslationCatalog(c.index, raw)
	if err != nil {
		t.Fatal(err)
	}
	if state, v := c.state(c.index.entries[0]); state != translationUnknown || v.problem == "" {
		t.Fatal(state, v)
	}
}
