package util

import "testing"

func TestDecodedPoFields(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"compact", "msgstr\"Salut %d\"", "Salut %d"},
		{"tab", "msgstr\t\" a\tb \"", " a\tb "},
		{"adjacent", "msgstr \"\\x25\"\"d\\45\" \"7\"", "%d%7"},
		{"keyword", "msgstr\n\n\"a\"", "a"},
		{"blank", "msgstr \"\\x25\"\n\n\"d\"", "%d"},
		{"splice", "msgstr \"\\x2\\\r\n5d\"", "]"},
		{"tail", "msgstr \"#\\\"\" # \"\\q\"", "#\""},
		{"bytes", "msgstr \"\xff\\777\\xFF\\0x\"\"y\"", "\xff\xff\xffy"},
		{"controls", "msgstr \"\\a\\b\\f\\v\\t\\r\\n\\\\n\"", "\a\b\f\v\t\r\n\\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := scanRawPoEntries("", "", []byte("msgid \"a\"\n"+tc.input))[0]
			fields, err := entry.decodedFields()
			if err != nil || len(fields) != 2 || fields[1].Value != tc.want || fields[1].LastLine != entry.LastLine {
				t.Fatalf("decoded %+v, %v, want %q", fields, err, tc.want)
			}
		})
	}
}

func TestDecodedPoDeclarations(t *testing.T) {
	data := []byte("msgctxt\"\" msgid\"a\" msgid_plural\"b\" msgstr [ 2 ] \"x\" msgstr[0]\"\"")
	fields, err := scanRawPoEntries("", "", data)[0].decodedFields()
	if err != nil || len(fields) != 5 || fields[3].Index != " 2 " || fields[4].Index != "0" {
		t.Fatalf("declarations: %+v, %v", fields, err)
	}
	for i, want := range []string{"", "a", "b", "x", ""} {
		if fields[i].Value != want {
			t.Errorf("field %d: got %q, want %q", i, fields[i].Value, want)
		}
	}
}

func TestInvalidPoLiteral(t *testing.T) {
	for _, bad := range []string{"\"\\q\"", "\"\\x\"\"a\"", "\"\\8\"", "\"open", "\"x\" junk", "\"x\"\n\"\\q\"", "junk \"a\"", ""} {
		entry := scanRawPoEntries("", "", []byte("#= c-format\nmsgid\"a\"\nmsgstr "+bad))[0]
		if fields, err := entry.decodedFields(); err == nil || fields != nil || entry.Lines[0].Raw != "#= c-format" {
			t.Errorf("malformed %q: %+v, %v", bad, fields, err)
		}
	}
}
