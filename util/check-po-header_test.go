package util

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHeaderEvidence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	const head = `# note
msgid ""
msgstr ""
"Lan"
"gu\
age: de\n\
X-Time: 04:30\n\
language: en"`
	data := []byte(head + "\nmsgid \"body\"\nmsgstr bad\nmsgid \"\"\n\"body\"\n\"bad\\q\"\nmsgstr \"translation\"")
	got, err := extractPoEvidence("", "", data, false)
	h := got.Original[0].Evidence
	want := []headerDeclaration{{"Language", " de", 4, 6}, {"X-Time", " 04:30", 7, 7}, {"language", " en", 8, 8}}
	if err != nil || h.origin != headerOriginal || !slices.Equal(h.fields, want) ||
		!slices.Equal(h.lookup("LANGUAGE"), []headerDeclaration{want[0], want[2]}) {
		t.Fatalf("original: %+v, %v", h, err)
	}
	input := []byte(strings.Replace(head, `msgstr ""`, "msgstr # comment", 1))
	read := func(native CheckResult, expected CheckResult, origin headerOrigin) {
		t.Helper()
		got, err := extractPoEvidence("", "", input, false)
		status := msgfmtResult{status: native}.extractionStatus(err)
		h := got.Original[0].Evidence
		if status != expected || h.origin != origin || origin == headerRecovered && !slices.Equal(h.fields, want) {
			t.Fatalf("status %v, evidence %+v, error %v", status, h, err)
		}
	}
	read(CheckFailed, CheckError, headerUnknown)
	if err := os.WriteFile(filepath.Join(dir, "msgcat"), []byte("#!/bin/sh\nprintf '%s' \"$COPY\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COPY", `msgid "" msgstr "language: en\nLanguage: de\nX-Time: 04:30"`)
	read(CheckPassed, CheckError, headerUnknown)
	read(CheckFailed, CheckFailed, headerUnknown)
	t.Setenv("COPY", `msgid "" msgstr "Language: de\nX-Time: 04:30\nlanguage: en"`)
	read(CheckPassed, CheckPassed, headerRecovered)
	const valid = `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Language: fr\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"

msgid "yes"
msgstr "oui"
`
	original := "# note\n" + strings.Replace(valid, `msgstr ""`, "msgstr # comment", 1)
	wrong := strings.Replace(original, "Language: fr", "Language: de", 1)
	tools := map[string]string{
		"msgfmt": `if test "$REJECT" = yes; then
	echo '<stdin>:3: syntax error' >&2
	echo 'msgfmt: found 1 fatal error' >&2
	exit 1
fi`,
		"msgcat": `echo called >>"$CALLS"
test -n "$COPY" || exit 2
printf '%s' "$COPY"`,
	}
	for tool, script := range tools {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, disabled := range []bool{false, true} {
		s := checkSession{policy: localGitProject, invocation: &CheckInvocation{NoGoFormatCheck: disabled}}
		check := func(data, copyData, reject string, want CheckResult, messages ...string) {
			t.Helper()
			t.Setenv("COPY", copyData)
			t.Setenv("REJECT", reject)
			calls := filepath.Join(t.TempDir(), "calls")
			t.Setenv("CALLS", calls)
			var result CheckResult
			out := adviceOutput(t, func() {
				result = s.checkInherited("abcdef0", "po/fr.po", []byte(data), true).result
			})
			b, err := os.ReadFile(calls)
			if err != nil || string(b) != "called\n" {
				t.Errorf("msgcat calls: %q, %v", b, err)
			}

			if result != want || strings.Count(out, "ERROR") != len(messages) {
				t.Errorf("disabled=%t result=%v, want %v: %s", disabled, result, want, out)
			}
			for _, msg := range messages {
				if strings.Count(out, msg) != 1 {
					t.Errorf("expected %q once: %s", msg, out)
				}
			}
		}
		const unknown = "[po/fr.po@abcdef0]  cannot recover PO content: cannot verify header at line 1"
		check(wrong, valid, "", CheckError, unknown)
		injected := strings.Replace(valid, "\n\n", "\n\"Plural-Forms: nplurals=0; plural=0;\\n\"\n\n", 1)
		check(original, injected, "", CheckError, unknown)
		const plural = `
msgid "item"
msgid_plural "items"
msgstr[0] "unité"
msgstr[1] "unités"
`
		check(original+plural, strings.Replace(valid, "UTF-8", "ASCII", 1)+plural, "", CheckError, unknown)
		if !disabled {
			badBody := strings.Replace(plural, "unités", `unités\n`, 1)
			check(original+badBody, injected+badBody, "", CheckError, unknown, `[po/fr.po@abcdef0:12]  msgstr[1] unexpectedly ends with '\n' [Go]`)
		}
		const syntax = "[po/fr.po@abcdef0:3]  syntax error"
		check(wrong, valid, "yes", CheckFailed, syntax, "found 1 fatal error", "fail to check po")
		check(wrong+"# \xff\n", "", "yes", CheckError, syntax, "found 1 fatal error", "fail to check po", "msgcat:", "[po/fr.po@abcdef0:11]  encoding.raw")
		check(original, valid, "", CheckPassed)
		check(wrong, strings.Replace(valid, "Language: fr", "Language: de", 1), "", CheckFailed, `[po/fr.po@abcdef0:5]  header.locale-mismatch expected Language "fr", got "de" [Git]`)
	}
}

func TestDecodedHeader(t *testing.T) {
	const header = `msgid ""
msgstr "Project-Id-Ver"
"sion: Gitk 1\nX: one\nX:  two "`
	entries, err := decodePoCatalog("de.po", "", []byte(header))
	if err != nil || len(entries) != 1 {
		t.Fatalf("decode: %v, entries: %d", err, len(entries))
	}
	want := []string{"Project-Id-Version: Gitk 1", "X: one", "X:  two "}
	lines := entries[0].Header
	if !slices.Equal(lines, want) {
		t.Fatalf("decoded header: %q", lines)
	}
	generic := checkSession{invocation: new(CheckInvocation)}
	for range 2 {
		project := decodedProject(entries)
		if project != "Gitk" || generic.project(project, "de.po").ProjectName != "Gitk" {
			t.Fatalf("generic project selection for %q", project)
		}
		if !slices.Equal(entries[0].Header, want) || &entries[0].Header[0] != &lines[0] {
			t.Fatal("project lookup modified or replaced header lines")
		}
	}
}

func TestDecodedNonHeaders(t *testing.T) {
	for _, data := range []string{
		`msgid "text"
msgstr "Project-Id-Version: Git"`,
		`msgctxt ""
msgid ""
msgstr "Project-Id-Version: Git"`,
		`#~ msgid ""
#~ msgstr "Project-Id-Version: Git"`,
	} {
		entries, err := decodePoCatalog("", "", []byte(data))
		if err != nil || len(entries) != 1 || entries[0].Header != nil || decodedProject(entries) != "" {
			t.Errorf("expected non-header for %q, got %+v, %v", data, entries, err)
		}
	}
}

func TestRecoveredHeader(t *testing.T) {
	original, err := decodePoCatalog("", "", []byte(`msgid ""
msgstr "Project-Id-Version: Git\q"`))
	if err == nil || len(original) != 1 || original[0].Header != nil {
		t.Fatalf("expected undecodable header: %+v, %v", original, err)
	}
	copyEntries, err := decodePoCatalog("", "", []byte(`msgid ""
msgstr "Project-Id-Version: Git"`))
	if err != nil {
		t.Fatal(err)
	}
	if err := recoverPoEntries(original, copyEntries); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(original[0].Header, []string{"Project-Id-Version: Git"}) {
		t.Fatalf("recovered header: %q", original[0].Header)
	}
}

func TestFormatHeader(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"\"\n" +
		`"Project-Id-Version: demo\nContent-T"` + "\n" +
		`"ype: text/plain; charset=UTF-8\nX: one\nX:  two \n"` + "\n"
	const bad = "msgid \"x\"\nmsgstr \"\"\n\"\xe9\"\n"
	for _, tc := range []struct{ data, reason string }{
		{header + header, "duplicate header"},
		{header + bad, "charset mismatch"},
		{strings.ToLower(header) + bad, "charset mismatch"},
		{strings.Replace(header, "Content-T", `X-Previous: charset=ISO-8859-1\nContent-T`, 1) + bad, ""},
		{strings.Replace(header, "UTF-8", "ASCII", 1) + bad, "charset mismatch"},
		{strings.Replace(header, "UTF-8", "ISO-8859-1", 1) + bad, ""},
		{strings.Replace(header, "UTF-8", "unknown", 1) + bad, ""},
		{header + strings.Replace(bad, "\xe9", `\351`, 1), ""},
		{header + strings.Replace(bad, "\xe9\"", "é\" # \xe9", 1), ""},
		{header, ""},
	} {
		s := checkSession{invocation: new(CheckInvocation)}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "de.po"}, "de", []byte(tc.data))
		items := a.findings.Ordered()
		if tc.reason == "" {
			if len(items) != 0 || a.status != CheckPassed {
				t.Errorf("unexpected findings for %q: %+v", tc.data, a)
			}
		} else if a.status != CheckFailed || len(items) != 1 || items[0].Reason != tc.reason || len(items[0].TargetGroups) == 0 {
			t.Errorf("expected %s for %q: %+v", tc.reason, tc.data, a)
		}
	}
	entries, _ := decodePoCatalog("", "", []byte(header))
	if decodedProject(entries) != "demo" || strings.Join(entries[0].Header[2:], "|") != "X: one|X:  two |" {
		t.Fatal("lost header fields")
	}
}
