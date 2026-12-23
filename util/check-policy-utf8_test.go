package util

import (
	"fmt"
	"strings"
	"testing"
)

func TestUnicodeByteOffsets(t *testing.T) {
	for _, suffix := range []string{"\xff", `\377`} {
		prefix := "# comment\r\nmsgid \"a\"\r\nmsgstr \"�\"\r\n\""
		data := []byte(prefix + suffix + "\"")
		entries, err := decodePoCatalog("fr.po", "", data)
		if err != nil {
			t.Fatal(err)
		}
		got := checkGitUTF8(data, entries)
		if len(got) != 1 || !strings.Contains(got[0].message, fmt.Sprintf("byte=%d", len(prefix))) {
			t.Errorf("invalid %q: %+v", suffix, got)
		}
	}
}

func TestGitUTF8(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Content-Type: text/plain; charset=ISO-8859-1\\n\"\n"
	const body = "msgid \"x\"\nmsgstr \"\xe9\"\n"
	const plural = "msgid \"item\"\nmsgid_plural \"items\"\n"
	type issue struct {
		field       string
		first, last int
	}
	raw := func(n int) []issue { return []issue{{"file", n, n}} }
	for _, tc := range []struct {
		data string
		want []issue
	}{
		{header + body, raw(4)},
		{"msgid \"\"\nmsgstr \"X: \xe9\"", raw(2)},
		{"# \xe9\r\n" + header, raw(1)},
		{header + "# �\xe9", raw(3)},
		{header + "#~ msgid \"old\"\n#~ msgstr \"\xe9\"", raw(4)},
		{header + "#~ msgid \"old\"\n#~ msgstr \"\\351\"", nil},
		{"msgid \"\"\nmsgstr \"X: \\351\"", []issue{{"msgstr", 2, 2}}},
		{"#, fuzzy\nmsgid \"x\"\nmsgstr \"\"\n\"\\351\"", []issue{{"msgstr", 3, 4}}},
		{"msgid \"x\"\nmsgstr \"\\351\" # \xe9", []issue{{"file", 2, 2}, {"msgstr", 2, 2}}},
		{"msgid \"x\"\nmsgstr \"\\303\\251\"", nil},
		{"msgid \"x\"\nmsgstr \"\"\n\"\\303\"\n\"\\251\"", nil},
		{plural + "msgstr[0] \"\\303\"\nmsgstr[1] \"\\251\"", []issue{{"msgstr[0]", 3, 3}, {"msgstr[1]", 4, 4}}},
		{plural + "msgstr[0] \"\xe9\" msgstr[1] \"\\xe9\"", []issue{{"file", 3, 3}, {"msgstr[1]", 3, 3}}},
	} {
		for _, formats := range []bool{false, true} {
			data := []byte(tc.data)
			extraction, err := extractPoEvidence("de.po", "", data, formats)
			if err != nil {
				t.Fatal(err)
			}
			got := checkGitUTF8(data, extraction.Original)
			if len(got) != len(tc.want) {
				t.Errorf("formats=%v %q: got %+v, want %+v", formats, data, got, tc.want)
				continue
			}
			for i, g := range got {
				if (issue{g.field, g.first, g.last}) != tc.want[i] || g.status() != CheckFailed {
					t.Errorf("%q: got %+v, want %+v", data, g, tc.want[i])
				}
				if tc.data == header+"# �\xe9" && !strings.HasSuffix(g.message, "column 6") {
					t.Errorf("wrong byte position: %+v", g)
				}
			}
		}
	}
	s := checkSession{invocation: new(CheckInvocation)}
	a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "de.po"}, "de", []byte(header+body))
	if a.status != CheckPassed || len(a.findings.Ordered()) != 0 {
		t.Errorf("generic ISO-8859-1: %+v", a)
	}
}

func TestGitUTF8PartialDecode(t *testing.T) {
	data := []byte(`msgid "a"
msgid_plural "b"
msgstr[0] "\q"
msgstr[1] "\351"`)
	extraction, err := extractPoEvidence("de.po", "", data, false)
	got := checkGitUTF8(data, extraction.Original)
	if err != nil || len(got) != 1 || got[0].field != "msgstr[1]" {
		t.Fatalf("partial decode: %+v, %v", got, err)
	}
}
