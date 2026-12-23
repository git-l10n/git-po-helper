package util

import (
	"slices"
	"testing"
)

func TestMergeKeepsDeclarationAndEscape(t *testing.T) {
	data := []byte("msgid \"\"\nmsgstr \"Content-Type: text/plain; charset=ASCII\\nX-Test: \\351\\n\"\n")
	entries, _ := decodePoCatalog("fr.po", "", data)
	issues := append(checkGitUTF8(data, entries), checkGitMIME(entries[0].Evidence)...)
	a := poAssessment{status: CheckError}
	a.mergeGit("fr.po", "", data, entries, issues)
	if a.status != CheckError || len(a.findings.items) != 3 || a.findings.items[0].Rule != "encoding.translation" || a.findings.items[1].Rule != "header.mime" {
		t.Fatalf("%+v", a)
	}
}

func TestMergeInvalidByteColumns(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Content-Type: text/plain; charset=UTF-8\\n\"\nmsgid \"x\"\n"
	coverage, err := NewFormatCoverage("0.21")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ prefix, first, second string }{
		{"é", "10", "11"},
		{"中", "11", "12"},
		{"e\u0301", "10", "11"},
		{"\t", "17", "18"},
	} {
		data := []byte(header + "msgstr \"" + tc.prefix + "\xff\xff\"\n")
		entries, err := decodePoCatalog("fr.po", "rev", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, formats := range []bool{false, true} {
			first := msgfmtLine{text: "tmp:4:" + tc.first + ": invalid multibyte sequence"}
			second := msgfmtLine{text: "tmp:4:" + tc.second + ": invalid multibyte sequence"}
			a := poAssessment{native: msgfmtResult{input: "tmp", status: CheckFailed, lines: []msgfmtLine{first, second}}}
			if formats {
				checkFormatHeader("fr", coverage, entries, &a.findings)
			}
			a.mergeGit("fr.po", "rev", data, entries, checkGitUTF8(data, entries))
			if !slices.Equal(a.native.lines, []msgfmtLine{second}) || len(a.findings.items) != 1 ||
				!slices.Equal(a.findings.items[0].NativeDetails, []string{first.text}) {
				t.Fatalf("%q formats=%v: %+v", tc.prefix, formats, a)
			}
		}
	}
}

func TestMergeGitEvidence(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"Content-Type: text/plain; charset=UTF-8\\nPlural-Forms: nplurals=2; plural=5;\\n\"\n"
	coverage, err := NewFormatCoverage("0.21")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body, rule, native string
	}{
		{header, "header.structure", "3: duplicate message definition..."},
		{"msgid \"x\"\nmsgstr \"\xff\"\n", "encoding.raw", "4:9: invalid multibyte sequence"},
		{"", "format.plural", "2: nplurals = 2 but plural expression can produce values as large as 5"},
	} {
		data := []byte(header + tc.body)
		entries, err := decodePoCatalog("fr.po", "rev", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"normal", "disabled", "ambiguous"} {
			a := poAssessment{native: msgfmtResult{input: "tmp", status: CheckFailed}}
			var issues []headerIssue
			if mode != "disabled" {
				checkFormatHeader("fr", coverage, entries, &a.findings)
			}
			switch tc.rule {
			case "header.structure":
				_, issues = checkGitDeclarations(entries, false)
			case "encoding.raw":
				issues = checkGitUTF8(data, entries)
			case "format.plural":
				if mode == "disabled" {
					continue
				}
				checkFormatPlurals("fr", coverage, entries, &a.findings, true)
				if mode == "ambiguous" {
					f := a.findings.items[0]
					f.Occurrence++
					a.findings.Add(f)
				}
			}
			if mode == "ambiguous" {
				issues = append(issues, issues...)
			}
			left := []msgfmtLine{{text: "tmp:2: warning: Charset missing in header."},
				{text: "tmp:4:9: unknown\tmessage"}, {text: "tmp: invalid multibyte sequence"}}
			a.native.lines = append(slices.Clone(left), msgfmtLine{text: "tmp:" + tc.native})
			want := slices.Clone(a.native.lines)
			want[1].text = "tmp:4:9: unknown\\tmessage"
			if mode != "ambiguous" {
				want = want[:len(left)]
			}
			a.mergeGit("fr.po", "rev", data, entries, issues)
			if a.status != CheckFailed || !slices.Equal(a.native.lines, want) ||
				mode != "ambiguous" && (len(a.findings.items) != 1 || a.findings.items[0].Rule != tc.rule || !slices.Contains(a.findings.items[0].Sources, "native")) {
				t.Fatalf("%s %s: %+v", tc.rule, mode, a)
			}
		}
	}
}
