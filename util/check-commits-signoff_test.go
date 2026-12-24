package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestSignoffDecisions(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	const author = "张 三 <author@example.org>"
	const committer = "Anne O'Neil <anne@example.org>"
	const other = "Another <another@example.org>"
	const sign = "Signed-off-by: "
	info := commitInfo{
		author:    commitIdentity{raw: author, email: "author@example.org"},
		committer: commitIdentity{raw: committer, email: "anne@example.org"},
	}
	for _, tc := range []struct {
		body, want string
		result     CheckResult
	}{
		{sign + author + " \t", "", CheckPassed},
		{sign + committer, "signoff.author-unmatched", CheckPassed},
		{sign + other, "signoff.review", CheckFailed},
		{sign + "张 三 <another@example.org>", "signoff.review", CheckFailed},
		{sign + "Alias <author@example.org>", "signoff.name-mismatch", CheckPassed},
		{sign + other + "\nReviewed-by: " + committer + "\n" + sign + author, "", CheckPassed},
		{sign + author + "\n\nText\n\n" + sign + other, "signoff.review", CheckFailed},
		{sign + author + "\n" + sign + author + "\n" + sign + author, "signoff.duplicate", CheckPassed},
		{sign + "<author@example.org>", "has no signer name", CheckFailed},
		{sign + author + " extra", "has extra text", CheckFailed},
		{sign + author + "\n\nReviewed-by: " + author, "cannot find", CheckFailed},
	} {
		v := newCommitLog("abc1234")
		v.Meta["author"] = author + " 1234567890 +0000"
		v.Meta["committer"] = committer + " 1234567890 +0000"
		v.Msg = strings.Split("l10n: test\n\n"+tc.body, "\n")
		c := prCommit{entry: &v, parsed: true}
		c.collectContacts()
		var got CheckResult
		out := adviceOutput(t, func() {
			got = c.checkSigners(info, false)
			if !v.checkBody(&emailAdvice{}) {
				got = CheckFailed
			}
		})
		if got != tc.result || (tc.want != "" && strings.Count(out, tc.want) != 1) ||
			(!strings.HasPrefix(tc.want, "signoff.") && strings.Contains(out, "signoff.")) {
			t.Errorf("%q: result %v, want %v %q, got %s", tc.body, got, tc.result, tc.want, out)
		}
	}
}

func TestIncompleteSignoffMapping(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ntest \"$1\" = init || echo 'Alice <alice@example.org>'\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	v := newCommitLog("abcdef0")
	c := &prCommit{
		entry:   &v,
		parsed:  true,
		raw:     mappedIdentities{"Alice <alice@example.org>", "Alice <alice@example.org>"},
		signers: []signer{{line: 3, raw: "Alias <alias@example.org>"}},
	}
	err := mapPRContacts([]byte("dummy"), []*prCommit{c})
	if err == nil || !strings.Contains(err.Error(), "expected 3") || c.mapped.author != "" {
		t.Fatalf("partial results: %v, %v", c.mapped, err)
	}
	id := commitIdentity{email: "alice@example.org"}
	if c.checkSigners(commitInfo{author: id, committer: id}, true) != CheckPassed {
		t.Fatal("unavailable mapping triggered review")
	}
}
