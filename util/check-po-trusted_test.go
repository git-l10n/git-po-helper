package util

import (
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestTrustedFlags(t *testing.T) {
	const entry = "msgid \"File %s\"\nmsgstr \"\"\n"
	for _, tc := range []struct {
		template, po, family, reason string
	}{
		{"c-format", "fuzzy", "c", "mismatch"},
		{"", "c-format", "c", "mismatch"},
		{"no-perl-format", "", "perl", "mismatch"},
		{"", "no-sh-format", "sh", "mismatch"},
		{"no-c-format", "c-format", "c", "mismatch"},
		{"perl-format", "no-perl-format", "perl", "mismatch"},
		{"sh-format", "possible-sh-format", "sh", "mismatch"},
		{"possible-sh-format", "", "sh", "possible mismatch"},
		{"", "possible-perl-format", "perl", "possible mismatch"},
		{"c-format", "c-format\n#, no-c-format", "c", "conflict"},
		{"", "possible-sh-format, no-sh-format", "sh", "conflict"},
		{"c-format, no-sh-format", " fuzzy, no-sh-format ,\tc-format, c-format", "", ""},
		{"python-format", "range: 1..2", "", ""},
	} {
		snap, err := parseSnapshot([]byte("#, "+tc.template+"\n"+entry), "git.pot")
		if err != nil {
			t.Fatal(err)
		}
		entries, err := decodePoCatalog("fr.po", "HEAD", []byte("#= "+tc.po+"\n"+entry))
		if err != nil {
			t.Fatal(err)
		}
		source, ok := snap.trustedMatch(entries[0])
		if !ok {
			t.Fatal(tc)
		}
		var out FormatFindings
		compareTrustedFlags("fr", nil, entries[0], &out)
		if (len(out.items) != 0) != (tc.reason == "conflict") {
			t.Fatal(tc, out.items)
		}
		compareTrustedFlags("fr", &source, entries[0], &out)
		if tc.reason == "" && len(out.items) == 0 {
			continue
		}
		level := log.ErrorLevel
		if strings.HasPrefix(tc.reason, "possible") {
			level = log.WarnLevel
		}
		if len(out.items) != 1 || out.items[0].Family != tc.family || out.items[0].Reason != tc.reason ||
			out.items[0].Level != level || out.items[0].Expected == out.items[0].Actual {
			t.Errorf("%+v: %+v", tc, out.items)
		}
	}
}

func TestTrustedMatch(t *testing.T) {
	const entry = "msgid \"A\"\nmsgstr \"B\"\n"
	const contextual = "msgctxt \"\"\n" + entry
	snap, err := parseSnapshot([]byte(contextual), "git.pot")
	if err != nil {
		t.Fatal(err)
	}
	data := entry + contextual + "#~ msgctxt \"\"\n#~ msgid \"A\"\n#~ msgstr \"B\"\n"
	entries, err := decodePoCatalog("fr.po", "", []byte(data))
	if err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	for i, e := range entries {
		if _, ok := snap.trustedMatch(e); ok != (i == 1) {
			t.Errorf("entry %d matched: %t", i, ok)
		}
	}
}
