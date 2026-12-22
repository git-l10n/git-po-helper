package util

import "testing"

func TestRawPoEntries(t *testing.T) {
	data := []byte(`
#, fuzzy
#= c-format
msgctxt""
msgid	"a"
msgid_plural ""
msgstr[2]"x"
msgstr[0] ""
msgstr[2] "y"
msgid "a"
msgstr ""
msgid "a"
#~| msgid "old"
#~ msgid "a"
#~ msgstr "b"
# trailing
`)
	entries := scanRawPoEntries("po/fr.po", "rev", data)
	if len(entries) != 4 {
		t.Fatalf("entries: %+v", entries)
	}
	a, b, c, d := entries[0], entries[1], entries[2], entries[3]
	if a.Path != "po/fr.po" || a.Revision != "rev" || a.FirstLine != 2 || a.LastLine != 9 ||
		!a.HasContext || !a.HasID || !a.HasPlural || len(a.Lines) != 8 ||
		a.Lines[0].Kind != poLineFlagHashComma || a.Lines[1].Raw != "#= c-format" ||
		a.Lines[5].Index != "2" || a.Lines[6].Index != "0" || a.Lines[7].Index != "2" {
		t.Fatalf("plural: %+v", a)
	}
	if b.HasContext || b.HasPlural || b.Instance != 2 || c.Instance != 3 ||
		len(b.Lines) != 2 || b.Lines[1].Kind != poLineMsgstr || len(c.Lines) != 1 || c.Obsolete {
		t.Fatalf("duplicates: %+v %+v", b, c)
	}
	if !d.Obsolete || d.FirstLine != 13 || d.LastLine != 15 || !d.HasID {
		t.Fatalf("obsolete: %+v", d)
	}
}

func TestRawPoPhysicalRange(t *testing.T) {
	data := []byte("msgid \"x\\\r\ny\"\r\n\r\n\"z\"\r\nmsgstr \"\" # tail")
	entries := scanRawPoEntries("", "", data)
	if len(entries) != 1 || len(entries[0].Lines) != 3 || entries[0].Lines[0].LastLine != 2 ||
		entries[0].Lines[1].FirstLine != 4 || entries[0].LastLine != 5 {
		t.Fatalf("range: %+v", entries)
	}
}

func TestRawPoSharedLine(t *testing.T) {
	data := []byte(`msgid "a \" msgstr"msgid_plural "b" msgstr [ 0 ] "x" msgstr	[2] "y" msgid "c" msgstr "z" # msgid "ignored"`)
	e := scanRawPoEntries("", "", data)
	if len(e) != 2 || e[0].LastLine != 1 || e[1].FirstLine != 1 ||
		len(e[0].Lines) != 4 || !e[0].HasPlural || len(e[1].Lines) != 2 ||
		e[1].Lines[1].Kind != poLineMsgstr || e[1].Lines[1].Raw != `msgstr "z" # msgid "ignored"` {
		t.Fatalf("entries: %+v", e)
	}
	for i, want := range []string{" 0 ", "2"} {
		if line := e[0].Lines[i+2]; line.Kind != poLineMsgstrN || line.Index != want {
			t.Fatalf("form: %+v", line)
		}
	}
}
