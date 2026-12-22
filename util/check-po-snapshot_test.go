package util

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const samplePOT = "msgid \"one\"\nmsgstr \"\"\n"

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
		s, err := commitSession("pull_request_target", path)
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
	for _, file := range []string{"fr.po", "de.po"} {
		if fresh.compareGitCatalog("", file, []byte(samplePOT)) != CheckPassed {
			t.Fatal("lost snapshot")
		}
	}
	if fresh.compareGitCatalog("", "bad.po", []byte(samplePOT+samplePOT)) != CheckFailed {
		t.Fatal("accepted duplicate PO entry")
	}
}
