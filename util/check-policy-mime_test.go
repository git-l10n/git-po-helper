package util

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestGitMIME(t *testing.T) {
	const valid = "text/plain; charset=UTF-8"
	for _, tc := range []struct{ value, reason string }{
		{valid, ""},
		{"text / plain; charset=UTF-8", ""},
		{"text\t/\tplain; charset=UTF-8", ""},
		{"text/pl ain; charset=UTF-8", "expected"},
		{" TEXT/PLAIN ; Charset\t= \"utf-8\" ", ""},
		{`text/plain; x="a\";charset=BAD"; charset="U\TF-8"; y=z`, ""},
		{valid + "; CHARSET=UTF-8", "duplicate"},
		{valid + "; charset=ASCII", "duplicate"},
		{"text/html; charset=UTF-8", "expected"},
		{"text/plain", "expected"},
		{"text/plain; charset=ISO-8859-1", "expected"},
		{`text/plain; charset=""`, "expected"},
		{`text/plain; charset="UTF-8`, "invalid"},
		{"text/plain; charset=", "invalid"},
		{"", "expected"},
	} {
		h := &headerEvidence{fields: []headerDeclaration{{"content-type", tc.value, 3, 4}, {"Content-Transfer-Encoding", " 8BIT ", 5, 5}}}
		issues := checkGitMIME(h)
		if tc.reason == "" && len(issues) != 0 || tc.reason != "" && (len(issues) != 1 ||
			issues[0].rule != "header.mime" || issues[0].level != log.ErrorLevel ||
			issues[0].first != 3 || issues[0].last != 4 || !strings.HasPrefix(issues[0].message, tc.reason)) {
			t.Errorf("%q: %+v", tc.value, issues)
		}
	}
	h := &headerEvidence{}
	if issues := checkGitMIME(h); len(issues) != 2 || issues[0].status() != CheckFailed ||
		issues[1].level != log.ErrorLevel || issues[1].status() != CheckFailed {
		t.Fatalf("missing fields: %+v", issues)
	}
	for _, value := range []string{"", "base64"} {
		h.fields = []headerDeclaration{{"Content-Type", "", 3, 3}, {"Content-Type", "", 4, 4}, {"Content-Transfer-Encoding", value, 5, 6}}
		if issues := checkGitMIME(h); len(issues) != 1 || issues[0].rule != "header.transfer" ||
			issues[0].first != 5 || issues[0].last != 6 || issues[0].level != log.ErrorLevel {
			t.Errorf("%q: %+v", value, issues)
		}
	}
}

const quotedMIME = `msgid ""
msgstr ""
"Project-Id-Version: Gitk 1\n"
"PO-Revision-Date: 2026-01-01 00:00+0000\n"
"Last-Translator: Translator <t@example.com>\n"
"Language-Team: French\n"
"Language: fr\n"
"MIME-Version: 1.0\n"
"Content-Type: text/plain; Charset = \"utf-8\"\n"
"Content-Transfer-Encoding: 8bit\n"

msgctxt "context"
msgid "yes"
msgstr "oui"
`

func TestGitMIMENative(t *testing.T) {
	results := []msgfmtResult{{}, {lines: []msgfmtLine{{text: "warning: charset missing"}}},
		{status: CheckFailed, lines: []msgfmtLine{{text: "invalid charset"}}}}
	if path, err := exec.LookPath("msgfmt"); err == nil {
		cmd := poCheckCommand(path, "-")
		cmd.Stdin = strings.NewReader(quotedMIME)
		r := collectMsgfmt(cmd)
		t.Logf("MIME valid, native status %v: %v", r.status, r.lines)
		if r.status == CheckError {
			t.Fatal(r.err)
		}
		results = append(results, r)
	}
	for _, native := range results {
		a := native.assessPo("fr.po", "", []byte(quotedMIME), nil, func(entries []decodedPoEntry, _ *FormatFindings) {
			h, issues := localGitProject.declarations(entries, false)
			if len(issues) != 1 || issues[0].rule != "header.project" || h == nil || len(checkGitMIME(h)) != 0 {
				t.Fatalf("unexpected declarations: %+v", issues)
			}
			minimum := map[string]string{"Git": "0.14", "Gitk": "0.16"}
			for _, p := range []projectPolicy{localGitProject, trustedGitProject, genericProject} {
				var out FormatFindings
				version := minimum[p.effectiveProject(decodedProject(entries))]
				checkStandaloneFeatures("fr", measuredVersion(version), entries, &out)
				if p == genericProject && len(out.items) != 0 || p != genericProject &&
					(len(out.items) != 1 || out.items[0].Rule != "format.compatibility") {
					t.Errorf("policy %v: %+v", p, out.items)
				}
			}
		})
		if a.status != native.status || !slices.Equal(a.native.lines, native.lines) {
			t.Errorf("lost native result: %+v", a)
		}
	}
}
