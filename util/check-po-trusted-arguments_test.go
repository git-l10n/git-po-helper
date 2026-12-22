package util

import (
	"slices"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func trustedResults(t *testing.T, minimum, pot, po string, native msgfmtResult) []FormatFinding {
	t.Helper()
	c, err := NewFormatCoverage(minimum)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := parseCatalog([]byte(pot), true, true)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := indexMessages(catalog.Entries)
	if err != nil {
		t.Fatal(err)
	}
	snap := templateSnapshot{messages: idx}
	var entries []decodedPoEntry
	var d pluralDistribution
	a := native.assessPo("fr.po", "rev", []byte(po), nil, func(decoded []decodedPoEntry, out *FormatFindings) {
		entries = decoded
		d = checkPluralFormula("(n != 1)", "2", FormatFindingKey{}, nil, out)
		formatParsers().check("fr", c, entries, d, out)
	})
	if a.extractionErr != nil || len(entries) != 1 {
		t.Fatal(a)
	}
	snap.checkTrusted("fr", c, entries, d, &a.findings)
	return a.findings.items
}

func TestTrustedRanges(t *testing.T) {
	const base = "#, c-format"
	const small = ", range: 1..2"
	const large = ", range: 1..5"
	const invalid = ", range: 2..1"
	const id = "\nmsgid \"%d item\"\nmsgid_plural \"%d items\"\n"
	for _, tc := range []struct{ pot, po, sources string }{
		{"", small, "Git POT"}, {small, "", "Go"},
		{large, small, "Git POT"}, {small, large, "Go"},
		{invalid, small, "Git POT"}, {small, invalid, "Go"},
		{small, small, ""}, {large, large, "Go,Git POT"},
	} {
		for _, many := range []string{"Many", "%d items"} {
			pot := base + tc.pot + id + "msgstr[0] \"\"\nmsgstr[1] \"\"\n"
			po := base + tc.po + id + "msgstr[0] \"One\"\nmsgstr[1] \"" + many + "\"\n"
			got := trustedResults(t, "0.14", pot, po, msgfmtResult{})
			if many != "Many" || tc.sources == "" {
				if len(got) != 0 {
					t.Error(tc, got)
				}
			} else if len(got) != 1 || got[0].Reason != "missing" || got[0].Form != 1 ||
				got[0].Level != log.ErrorLevel || strings.Join(got[0].Sources, ",") != tc.sources {
				t.Error(tc, got)
			}
		}
	}
}

func TestTrustedArguments(t *testing.T) {
	const bad = "msgid \"Hello %s\"\nmsgstr \"Hello %d\"\n"
	const template = "#, c-format\n" + bad
	for _, minimum := range []string{"0.14", "1.1"} {
		for _, flags := range []string{"", "#, no-c-format\n"} {
			got := trustedResults(t, minimum, template, flags+bad, msgfmtResult{})
			if len(got) != 2 || got[0].Reason != "mismatch" || got[1].Reason != "type" ||
				got[0].Level != log.ErrorLevel || got[1].Level != log.ErrorLevel ||
				(minimum == "1.1") != (len(got[1].TargetGroups) == 0) {
				t.Error(minimum, flags, got)
			}
		}
	}
	got := trustedResults(t, "1.1", template, "#= fuzzy\n"+bad, msgfmtResult{})
	if len(got) != 1 || got[0].Reason != "mismatch" {
		t.Error(got)
	}
	const sh = "msgid \"Hello $name\"\nmsgstr \"Hello\"\n"
	got = trustedResults(t, "0.14", "#, possible-sh-format\n"+sh, sh, msgfmtResult{})
	if len(got) != 2 || got[0].Level != log.WarnLevel || got[1].Level != log.ErrorLevel || got[1].Variable != "name" {
		t.Error(got)
	}
	const message = "fr.po:3: format specifications in 'msgid' and 'msgstr' for argument 1 are not the same"
	native := msgfmtResult{input: "fr.po", status: CheckFailed, lines: []msgfmtLine{{msgfmtDiagnostic, message}}}
	for _, data := range []string{template, "#= perl-format\n" + bad} {
		got = trustedResults(t, "0.14", data, data, native)
		if len(got) != 1 || !slices.Equal(got[0].Sources, []string{"Go", "native", "Git POT"}) ||
			!slices.Equal(got[0].NativeDetails, []string{message}) {
			t.Error(data, got)
		}
	}
}
