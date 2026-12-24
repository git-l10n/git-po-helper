package util

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

const samplePOT = "msgid \"one\"\nmsgstr \"\"\n"

type potResponse struct {
	body  string
	loads int
}

func (p *potResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	p.loads++
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(p.body)), Request: req}, nil
}

func datedCatalog(file, date, body string) string {
	return strings.Replace(gitCatalogFixture(file, body), "Language:", "POT-Creation-Date: "+date+"\\n\"\n\"Language:", 1)
}

func TestOptionalSnapshotDate(t *testing.T) {
	for _, d := range []string{"", "YEAR-MO-DA HO:MI+ZONE", "2024-01-01 12:00",
		"2024-01-01 12:00+0000\\npot-creation-date: 2024-01-01 12:00+0000"} {
		snap, err := parseSnapshot([]byte(datedCatalog("fr.po", d, samplePOT)), "test")
		if err != nil || snap.created != nil {
			t.Errorf("date %q: %+v, %v", d, snap, err)
		}
	}
}

func TestSnapshotDate(t *testing.T) {
	defer viper.Set("check-po--no-check-filter", viper.Get("check-po--no-check-filter"))
	viper.Set("check-po--no-check-filter", true)
	defer log.SetOutput(log.StandardLogger().Out)
	defer log.SetLevel(log.GetLevel())
	var out bytes.Buffer
	log.SetOutput(&out)
	const entry = "msgid \"one\"\nmsgstr \"un\"\n"
	const different = "2024-01-01 00:00+0000"
	const rule = "header.pot-creation-date"
	path := filepath.Join(t.TempDir(), "git.pot")
	for _, option := range []string{path, "download"} {
		response := new(potResponse)
		session := func() *checkSession {
			s, err := (&CheckInvocation{NoGoFormatCheck: true}).gitSession(option, option == path)
			if err != nil {
				t.Fatal(err)
			}
			s.git.transport = response
			return s
		}
		replace := func(date, body string) {
			response.body = datedCatalog("fr.po", date, body)
			writeReviewCheckFile(t, path, response.body)
		}
		replace("2024-01-01 08:01+0800", samplePOT)
		s := session()
		first, err := s.snapshot()
		if err != nil || first.created == nil || first.digest != sha256.Sum256([]byte(response.body)) {
			t.Fatal(first, err)
		}
		replace(different, strings.Replace(samplePOT, "one", "two", 1))
		for _, tc := range []struct {
			locale, date string
			level        log.Level
			want         int
			history      bool
		}{
			{"fr", different, log.InfoLevel, 0, false},
			{"pt", different, log.DebugLevel, 1, false},
			{"de", different, log.DebugLevel, 1, true},
			{"es", "2024-01-01 00:01+0000", log.DebugLevel, 0, false},
			{"it", "invalid", log.DebugLevel, 0, false},
		} {
			log.SetLevel(tc.level)
			out.Reset()
			file := "po/" + tc.locale + ".po"
			raw := datedCatalog(file, tc.date, entry)
			const head = "abcdef123456"
			if tc.history {
				tmp := filepath.Join(t.TempDir(), filepath.Base(file))
				writeReviewCheckFile(t, tmp, raw)
				rev := &FileRevision{Revision: head, File: file, tmpfile: tmp, cached: true}
				if got := s.checkPoFileWithPrompt(tc.locale, false, "", rev); got != CheckPassed || strings.Contains(out.String(), rule) {
					t.Fatal(file, got, out.String())
				}
				out.Reset()
			}
			for range 2 {
				if got := s.compareGitCatalog(head, file, []byte(raw)); got != CheckPassed {
					t.Fatal(file, got, out.String())
				}
			}
			if strings.Count(out.String(), rule) != tc.want {
				t.Error(file, out.String())
			}
		}
		if option == path {
			file := filepath.Join(t.TempDir(), "fr.po")
			writeReviewCheckFile(t, file, datedCatalog(file, different, entry))
			out.Reset()
			if got := s.checkPoFileWithPrompt("fr", true, "", &FileRevision{File: file}); got != CheckPassed || strings.Count(out.String(), rule) != 1 {
				t.Fatal(got, out.String())
			}
		}
		next, err := session().snapshot()
		if err != nil || next.created == nil || next.created.date.Equal(first.created.date) ||
			next.digest != sha256.Sum256([]byte(response.body)) || next.messages.entries[0].MsgID != "two" ||
			(option == "download" && response.loads != 2) {
			t.Fatal(next, err, response.loads)
		}
	}
}

func TestFinalHeaderCache(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	const head = "abcdef123456"
	const entry = "msgid \"one\"\nmsgstr \"un\"\n"
	data := []byte(gitCatalogFixture("pt.po", entry))
	path := filepath.Join(t.TempDir(), "git.pot")
	if err := os.WriteFile(path, []byte(samplePOT), 0600); err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{"no", path} {
		for _, off := range []bool{true, false} {
			s, err := (&CheckInvocation{NoGoFormatCheck: off}).commitSession("pull_request", option)
			if err != nil {
				t.Fatal(err)
			}
			out := adviceOutput(t, func() {
				s.beginFormats(head)
				defer s.drainFormats()
				for _, file := range []string{"po/pt.po", "po/pt_PT.po", "po/pt_PT.po"} {
					want := CheckPassed
					if file != "po/pt.po" {
						want = CheckFailed
					}
					if got := s.compareGitCatalog(head, file, data); got != want {
						t.Errorf("%s: got %v want %v", file, got, want)
					}
				}
			})
			if strings.Count(out, "header.locale-mismatch") != 1 || !strings.Contains(out, "po/pt_PT.po") {
				t.Errorf("%s off=%v: %s", option, off, out)
			}
		}
	}
}

func TestLocalInheritedHeader(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	defer viper.Set("pot-file", viper.Get("pot-file"))
	const file = "po/pt_PT.po"
	const entry = "msgid \"one\"\nmsgstr \"um\"\n"
	preparePoFilterTestRepo(t, "")
	git := func(args ...string) string {
		out, err := replayGit(".", args...)
		if err != nil {
			t.Fatal(args, err)
		}
		return strings.TrimSpace(string(out))
	}
	writeReviewCheckFile(t, file, gitCatalogFixture("pt.po", entry))
	git("add", file)
	git("commit", "-m", "add old translation")
	old := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-m", "unrelated")
	head := git("rev-parse", "HEAD")
	writeReviewCheckFile(t, file, gitCatalogFixture("pt.po", strings.Replace(entry, "um", "uma", 1)))
	git("commit", "-m", "inherited content", "--", file)
	inherited := git("rev-parse", "HEAD")
	viper.Set("pot-file", "no")
	for _, modeOnly := range []bool{true, false} {
		s, err := (&CheckInvocation{NoGoFormatCheck: true}).commitSession("push", "no")
		if err != nil {
			t.Fatal(err)
		}
		change := treeChange{path: file, status: 'M', oldOID: "a", newOID: git("rev-parse", old+":"+file)}
		want, count := CheckFailed, 3
		if modeOnly {
			change.oldOID = change.newOID
			want, count = CheckPassed, 1
		}
		out := adviceOutput(t, func() {
			_, result, _ := s.checkChangedFiles(old, []treeChange{change}, map[string]bool{}, false, false)
			if result != want {
				t.Errorf("history: got %v want %v", result, want)
			}
			for rev, want := range map[string]CheckResult{old: want, head: want, inherited: CheckFailed} {
				if got := s.checkUnfinishedBlobs(rev, []string{file}, nil); got != want {
					t.Errorf("%s: got %v want %v", rev, got, want)
				}
			}
		})
		if strings.Count(out, "header.locale-mismatch") != count {
			t.Errorf("modeOnly=%v: %s", modeOnly, out)
		}
		if modeOnly {
			path := filepath.Join(t.TempDir(), "git.pot")
			writeReviewCheckFile(t, path, "msgid \"missing\"\nmsgstr \"\"\n")
			viper.Set("pot-file", path)
			out := adviceOutput(t, func() {
				s.checkUnfinishedBlobs(head, []string{file}, nil)
			})
			if !strings.Contains(out, "1 new") || strings.Contains(out, "header.locale-mismatch") {
				t.Fatal(out)
			}
			viper.Set("pot-file", "no")
		}
	}
}

func TestGitCatalogHorizontalWhitespace(t *testing.T) {
	const data = `msgid "" ""
msgstr ""
"Project-Id-Version: Git\n"

msgctxt "count"
msgid "one"
msgid_plural "many"
msgstr[0] "one"
msgstr[1] "many"
`
	for _, sep := range []string{" ", "\t", " \t  ", "  "} {
		raw := []byte(strings.ReplaceAll(data, " \"", sep+"\""))
		if err := validateGitProject(raw); err != nil {
			t.Fatalf("separator %q: %v", sep, err)
		}
		snap, err := parseSnapshot(raw, "fixture")
		if err != nil {
			t.Fatalf("separator %q: %v", sep, err)
		}
		e := snap.messages.entries[0]
		if e.MsgCtxt == nil || *e.MsgCtxt != "count" || e.MsgID != "one" ||
			e.MsgIDPlural != "many" || len(e.MsgStr) != 2 || e.MsgStr[1] != "many" {
			t.Fatalf("separator %q: %+v", sep, e)
		}
	}
}

func TestGitPOTTransport(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	client := httpClient()
	tr := client.Transport.(*http.Transport)
	tr.Proxy = nil
	resp, err := client.Get(server.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("accepted untrusted certificate")
	}
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &unknown) {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	tr = tr.Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: roots, ServerName: "wrong.example"}
	client.Transport = tr
	resp, err = client.Get(server.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("accepted mismatched hostname")
	}
	var mismatch x509.HostnameError
	if !errors.As(err, &mismatch) {
		t.Fatal(err)
	}
	for url, allowed := range map[string]bool{PotFileURL: true, "https://raw.githubusercontent.com/git-l10n/pot-changes/pot/master/po/git.pot": true, "http://github.com/file": false, "https://github.com.example.org/file": false, server.URL: false} {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (checkGitDownload(req, []*http.Request{req}) == nil) != allowed {
			t.Errorf("redirect %s", url)
		}
	}
}

func TestStrictGitSnapshot(t *testing.T) {
	for _, bad := range []string{"", `{"entries":[]}`, "msgid \"\"\nmsgstr \"Header: x\\n\"\n", "#~ msgid \"one\"\n#~ msgstr \"\"\n", samplePOT + "msgid \"two\"\n", samplePOT + samplePOT, "#, c-format\n#= no-c-format\n" + samplePOT, "msgid \"one\"\nmsgid_plural \"\"\nmsgstr[0] \"\"\n"} {
		if _, err := parseSnapshot([]byte(bad), "test"); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestGitSnapshotIdentity(t *testing.T) {
	parse := func(raw string) messageIndex {
		t.Helper()
		snap, err := parseSnapshot([]byte(raw), "test")
		if err != nil {
			t.Fatal(err)
		}
		return snap.messages
	}
	const contextual = "msgctxt \"\"\n" + samplePOT
	const plural = "msgid \"one\"\nmsgid_plural \"many\"\nmsgstr[0] \"\"\nmsgstr[1] \"\"\n"
	idx := parse(samplePOT + contextual)
	if d := idx.compare(parse(contextual + samplePOT)); len(d.order) != 1 || len(d.untranslated) != 2 {
		t.Fatalf("context: %+v", d)
	}
	if d := idx.compare(parse(contextual)); len(d.missing) != 1 || d.missing[0].MsgCtxt != nil {
		t.Fatalf("missing: %+v", d)
	}
	for _, pair := range [][2]string{{plural, samplePOT}, {samplePOT, plural}, {plural, strings.ReplaceAll(plural, "many", "more")}} {
		d := parse(pair[0]).compare(parse(pair[1]))
		if len(d.plural) != 1 || len(d.extra)+len(d.missing) != 0 {
			t.Errorf("plural: %+v", d)
		}
	}
}

func TestPluralMismatchReport(t *testing.T) {
	t.Chdir(t.TempDir())
	configureDirectReport(t)
	writeReviewCheckFile(t, "git.pot", potCheckPOHeader(`msgid "more\n"
msgid_plural "more\n"
msgstr[0] ""
msgstr[1] ""

msgid "byte"
msgstr ""

msgctxt "size"
msgid "byte"
msgid_plural "bytes"
msgstr[0] ""
msgstr[1] ""
`))
	writeReviewCheckFile(t, "de.po", `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Language: de\n"
"PO-Revision-Date: 2026-01-01 00:00+0000\n"
"Last-Translator: Tester <tester@example.org>\n"
"Language-Team: German\n"
"MIME-Version: 1.0\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"
"Plural-Forms: nplurals=2; plural=n != 1;\n"

msgid "more\n"
msgstr "mehr\n"

msgid "byte"
msgid_plural "bytes"
msgstr[0] "Byte"
msgstr[1] "Byte"

msgctxt "size"
msgid "byte"
msgid_plural "old bytes"
msgstr[0] "Byte"
msgstr[1] "Byte"
`)
	for _, format := range []string{"text", "markdown"} {
		inv := &CheckInvocation{ReportFormat: format}
		out := reportStdout(t, func() {
			if got := inv.CheckPo("auto", "git.pot", "de.po"); got != CheckFailed {
				t.Errorf("%s: got %v, want CheckFailed", format, got)
			}
		})
		file := inv.poReport.files[0]
		if file.syntaxPassed != 1 || file.issues[poIssue{"translation", "plural", log.ErrorLevel}] != 1 {
			t.Fatalf("%s: expected valid syntax and one plural error: %s", format, out)
		}
		// Both formats must pair each PO location with its own POT declaration.
		rest := out
		for _, want := range []string{
			"Plural mismatch", "3 inconsistent", "Entries:",
			"[de.po:13] missing msgid_plural", `msgid:    "more\n"`,
			`Expected: msgid_plural "more\n"`, "Found:    no msgid_plural",
			"[de.po:16] unexpected msgid_plural", `msgid:    "byte"`,
			"Expected: no msgid_plural", `Found:    msgid_plural "bytes"`,
			"[de.po:22] changed msgid_plural", `msgctxt:  "size"`, `msgid:    "byte"`,
			`Expected: msgid_plural "bytes"`, `Found:    msgid_plural "old bytes"`,
			"Update the PO file", "Result: FAILED",
		} {
			var ok bool
			if _, rest, ok = strings.Cut(rest, want); !ok {
				t.Fatalf("%s: missing %q in %s", format, want, out)
			}
		}
		if format == "markdown" && !strings.Contains(out, "```text\nEntries:\n") {
			t.Errorf("unfenced declarations: %s", out)
		}
	}
}

func TestGitIndexPreservesTemplateMetadata(t *testing.T) {
	snap, err := parseSnapshot([]byte("#, c-format\nmsgctxt \"\"\nmsgid \"one\"\nmsgid_plural \"many\"\nmsgstr[0] \"\"\nmsgstr[1] \"\"\n"), "test")
	if err != nil {
		t.Fatal(err)
	}
	e, pos, ok := snap.messages.lookup(messageKey{hasContext: true, id: "one"})
	if !ok || pos != 0 || e.EntryLocation != 3 || e.MsgIDPlural != "many" || !e.hasCFormatFlag() {
		t.Fatalf("lost metadata: %+v", e)
	}
	if _, _, ok := snap.messages.lookup(messageKey{id: "one"}); ok {
		t.Fatal("matched absent context")
	}
}

func TestGitSnapshotBatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.pot")
	session := func() *checkSession {
		s, err := new(CheckInvocation).commitSession("pull_request_target", path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	failed := session()
	if _, err := failed.snapshot(); err == nil {
		t.Fatal("accepted missing POT")
	}
	fresh := session()
	if fresh.checkUnfinishedBlobs("HEAD", nil, nil) != CheckPassed {
		t.Fatal("empty batch")
	}
	if err := os.WriteFile(path, []byte(samplePOT), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := failed.snapshot(); err == nil {
		t.Fatal("retried failed load")
	}
	snap, err := fresh.snapshot()
	if err != nil || snap.digest != sha256.Sum256([]byte(samplePOT)) || snap.source != path {
		t.Fatalf("%v %v", snap, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	const header = "msgid \"\"\nmsgstr \"Project-Id-Version: Git\\nContent-Type: text/plain; charset=UTF-8\\n\"\n\n"
	for _, file := range []string{"fr.po", "de.po"} {
		if fresh.compareGitCatalog("", file, []byte(header+samplePOT)) != CheckPassed {
			t.Fatal("lost snapshot")
		}
	}
	if fresh.compareGitCatalog("", "bad.po", []byte(header+samplePOT+samplePOT)) != CheckFailed {
		t.Fatal("accepted duplicate PO entry")
	}
}

func TestNativeTemplateSyntax(t *testing.T) {
	for _, bad := range []string{
		"msgid \"one\"\n#~ msgstr \"\"\n",
		"msgid \"one\\z\"\nmsgstr \"\"\n",
		"msgid \"one\"\nmsgid_plural \"many\"\nmsgstr[1] \"\"\nmsgstr[0] \"\"\n",
	} {
		if _, err := parseSnapshot([]byte(bad), "test"); err == nil || !strings.Contains(err.Error(), "msgfmt") {
			t.Errorf("expected msgfmt rejection for %q, got %v", bad, err)
		}
	}
	raw := []byte("msgid \"\"\nmsgstr \"Plural-Forms: nplurals=INTEGER; plural=EXPRESSION;\\n\"\n\n" +
		"msgid\"one\"\nmsgid_plural \"many\"\nmsgstr[0] \"\"\nmsgstr[1] \"\"\n")
	snap, err := parseSnapshot(raw, "test")
	if err != nil {
		t.Fatal(err)
	}
	if snap.digest != sha256.Sum256(raw) || snap.messages.entries[0].MsgIDPlural != "many" {
		t.Fatal("normalization changed the digest or lost the plural")
	}
}

func TestGitCatalogExtraction(t *testing.T) {
	const header = "msgid \"\"\nmsgstr \"\"\n\n\"Project-Id-Version: Git\\n\"\n\"Content-Type: text/plain; charset=UTF-8\\n\"\n\n"
	for _, translation := range []string{
		"msgstr\"bonjour\"",
		"msgstr \"bon\"\n\n\"jour\"",
		"msgstr \"bon\\\njour\"",
		"msgstr \"bonjour\" # comment",
	} {
		data := []byte(header + "msgid \"one\"\n" + translation + "\n")
		s, err := new(CheckInvocation).commitSession("pull_request", "no")
		if err != nil {
			t.Fatal(err)
		}
		if got := s.compareGitCatalog("HEAD", "fr.po", data); got != CheckPassed {
			t.Errorf("%q: got %v", translation, got)
		}
		po, catalog, err := extractGitCatalog(data, CheckPassed)
		if err != nil || validateGitProject(catalog) != nil || po.Entries[len(po.Entries)-1].MsgStrSingle() != "bonjour" {
			t.Errorf("%q: extraction failed: %v", translation, err)
		}
	}
}

func TestGitExtractionFailure(t *testing.T) {
	s, err := new(CheckInvocation).commitSession("pull_request", "no")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	key := catalogRevision{"HEAD", "fr.po"}
	for syntax, want := range map[CheckResult]CheckResult{CheckPassed: CheckError, CheckFailed: CheckFailed} {
		s.checked = map[catalogRevision]catalogStatus{key: {syntax: syntax, result: syntax}}
		if got := s.compareGitCatalog(key.revision, key.path, []byte("msgid \"one\"\nmsgstr\"bonjour\"\n")); got != want {
			t.Errorf("syntax %v: got %v, want %v", syntax, got, want)
		}
	}
}
