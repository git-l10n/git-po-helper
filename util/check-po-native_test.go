package util

import (
	"slices"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestNativeAssociation(t *testing.T) {
	const data = "#, c-format\nmsgid \"%s\\n\"\nmsgstr \"%d\"\n"
	const mismatch = ":3: format specifications in 'msgid' and 'msgstr' for argument 1 are not the same"
	const newline = ":2: 'msgid' and 'msgstr' entries do not both end with '\\n'"
	for _, input := range []string{"<stdin>", "/tmp/a:b.po"} {
		for _, ambiguous := range []bool{true, false} {
			r := msgfmtResult{input: input, status: CheckFailed, lines: []msgfmtLine{
				{msgfmtDiagnostic, input + mismatch}, {msgfmtDiagnostic, "  detail"},
				{msgfmtDiagnostic, input + newline}, {msgfmtDiagnostic, "other" + newline},
				{msgfmtDiagnostic, input + ":3: unknown"}, {msgfmtSummary, "msgfmt: found 2 fatal errors"},
				{msgfmtStatistics, "1 translated message."},
			}}
			got := r.assessPo("fr.po", "rev", []byte(data), nil, func(_ []decodedPoEntry, f *FormatFindings) {
				k := FormatFindingKey{Path: "fr.po", Revision: "rev", MsgID: "%s\n", FirstLine: 1, LastLine: 3, EntryInstance: 1, Phase: "translation", Rule: "format.newline", Reason: "end"}
				f.Add(FormatFinding{FormatFindingKey: k, Level: log.WarnLevel})
				k.Rule, k.Reason, k.Family, k.Argument, k.SourceField = "format.argument-mismatch", "type", "c", 1, "msgid"
				f.Add(FormatFinding{FormatFindingKey: k, Level: log.WarnLevel})
				if ambiguous {
					k.Occurrence = 2
					f.Add(FormatFinding{FormatFindingKey: k, Level: log.WarnLevel})
				}
			})
			want := slices.Clone(r.lines[3:])
			detail := []string{input + mismatch + "\n  detail"}
			if ambiguous {
				want = append(slices.Clone(r.lines[:2]), want...)
				detail = nil
			}
			items := got.findings.items
			if got.status != CheckFailed || !slices.Equal(got.native.lines, want) ||
				!slices.Equal(items[0].NativeDetails, []string{input + newline}) || items[0].Level != log.ErrorLevel ||
				!slices.Equal(items[1].NativeDetails, detail) {
				t.Fatalf("assessment = %+v", got)
			}
		}
	}
}

func TestNativePlural(t *testing.T) {
	e := scanRawPoEntries("fr.po", "", []byte("#, perl-for\\\nmat\nmsgid \"%s\"\nmsgid_plural \"%s items\"\nmsgstr[0] \"%d\"\n"))[0]
	k := FormatFindingKey{Phase: "translation", Rule: "format.argument-mismatch", Reason: "type", Family: "perl",
		HasForm: true, Argument: 1, SourceField: "msgid_plural"}
	const text = "format specifications in 'msgid_plural' and 'msgstr[0]' for argument 1 are not the same"
	if !k.nativeText(e, text) {
		t.Fatal("missed plural diagnostic")
	}
	k.Form = 1
	if k.nativeText(e, text) {
		t.Fatal("merged different forms")
	}
}
