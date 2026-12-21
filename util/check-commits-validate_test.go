package util

import (
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEncodingDiagnostics(t *testing.T) {
	v := newCommitLog("abcdef0")
	v.Meta["author"] = "Alice\xff"
	v.Meta["committer"] = "Bob\xfe"
	v.Msg = []string{"subject", "", "bad\x1b\xff"}
	check := func(want bool) string {
		return adviceOutput(t, func() {
			if v.checkEncoding() != want {
				t.Errorf("expected encoding validity %t", want)
			}
		})
	}
	out := check(false)
	for _, part := range []string{"author header", "committer header", "message line #3", `bad\x1b\xff`, "Check the original bytes"} {
		if !strings.Contains(out, part) {
			t.Errorf("missing %q in %s", part, out)
		}
	}
	if strings.Count(out, "Fix:") != 1 || !strings.Contains(out, "i18n.commitEncoding") {
		t.Error(out)
	}
	v.Meta["encoding"] = "bogus"
	out = check(false)
	if !strings.Contains(out, `unsupported encoding "bogus" in encoding header`) ||
		!strings.Contains(out, "use a supported encoding") || strings.Contains(out, "original bytes") {
		t.Error(out)
	}
	v.Meta["encoding"] = "ISO-8859-1"
	if out = check(true); out != "" {
		t.Error(out)
	}
	v.Meta["encoding"], v.Meta["author"], v.Meta["committer"] = "UTF-8", "Alice", "Bob"
	v.Msg[2] = "说明"
	if out = check(true); out != "" {
		t.Error(out)
	}
}

func TestBodyFixes(t *testing.T) {
	const sign = "Signed-off-by: Alice <alice@example.com>"
	long := strings.Repeat("x", 73)
	for _, tc := range []struct {
		body, want, avoid string
	}{
		{"\n" + sign + "\n", "Remove trailing blank line #4", "git commit -s"},
		{"\n\n" + sign, "Remove extra blank line #3", "git commit -s"},
		{"\nSigned-off-by: Alice <>", "Edit the Signed-off-by", "git commit -s"},
		{"\nsigned-off-by: Alice <>", "Correct the existing sign-off", "git commit -s"},
		{"\nSigned-off-by Alice <alice@example.com>", "Correct the existing sign-off", "git commit -s"},
		{"\nSigned-off-by trailers are translated in this update.", "git commit -s", "Correct the existing sign-off"},
		{"\n" + long[:72] + "\n" + long + "\n\n" + sign, "73 > 72", "line #3"},
	} {
		v := newCommitLog("abcdef0")
		v.Msg = strings.Split("l10n: subject\n"+tc.body, "\n")
		out := adviceOutput(t, func() { v.checkBody(&emailAdvice{}) })
		if !strings.Contains(out, tc.want) || strings.Contains(out, tc.avoid) {
			t.Errorf("body %q: %s", tc.body, out)
		}
	}
	v := newCommitLog("abcdef0")
	v.Msg = []string{"l10n: subject"}
	var advice emailAdvice
	out := adviceOutput(t, func() {
		v.checkBody(&advice)
		v.checkBody(&advice)
	})
	if strings.Count(out, "Fix: Add your own") != 2 || strings.Count(out, "git commit -s") != 1 {
		t.Error(out)
	}
}

func TestTrailerEmails(t *testing.T) {
	const sign = "Signed-off-by: NoReply <alice+git@example.org>\n"
	const bad = "signed-off-by: Bob <NO-Reply@example.com>"
	const good = "signed-off-by: Bob <bob@example.com>"
	for _, tc := range []struct {
		body, diagnostic string
		errors, warnings int
	}{
		{sign + "Reviewed-by: Alice", "#4: Reviewed-by has no email", 0, 1},
		{sign + "Reviewed-by: Alice <>", "#4: Reviewed-by has no email", 0, 1},
		{sign + "Reviewed-by:", "#4: Reviewed-by has no email", 1, 1},
		{sign + "ReViEwEd-By: Alice <noreply@example.com> (reviewer)", "#4: ReViEwEd-By uses", 0, 1},
		{sign + "Reviewed-by: Alice <alice@example.org> (reviewer)", "", 0, 0},
		{sign + "Signed-off-by: A <a@example.org> <b@example.org> (team)", "#4: Signed-off-by has an invalid", 1, 0},
		{sign + "Signed-off-by: Alice <>", "#4: Signed-off-by has no email", 1, 0},
		{good, "cannot find", 1, 0}, {bad, "#3: signed-off-by uses", 2, 0},
		{sign + good, "", 0, 0}, {sign + bad, "#4: signed-off-by uses", 1, 0},
		{sign + "Signed-off-by: A a@example.com", "#4: Signed-off-by has no email", 1, 0},
		{sign + "Tested-by: B <a@users.noreply.github.com>", "#4: Tested-by uses", 0, 1},
		{sign + "Tested-by: B <" + strings.Repeat("x", 80) + "@example.com>", "", 0, 0},
	} {
		v := newCommitLog("abcdef0")
		v.Msg = strings.Split("l10n: subject\n\n"+tc.body, "\n")
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = w
		ok := v.checkBody(&emailAdvice{})
		os.Stderr = old
		w.Close()
		data, err := io.ReadAll(r)
		r.Close()
		got := string(data)
		// Count findings separately from their follow-up advice.
		var errors, warnings int
		for _, line := range strings.Split(got, "\n") {
			if !strings.Contains(line, "commit abcdef0:") {
				continue
			}
			if strings.Contains(line, "ERROR") {
				errors++
			} else if strings.Contains(line, "WARNING") {
				warnings++
			}
		}
		if err != nil || ok != (tc.errors == 0) || errors != tc.errors ||
			warnings != tc.warnings || !strings.Contains(got, tc.diagnostic) {
			t.Errorf("%q: ok=%t err=%v output=%s", tc.body, ok, err, got)
		}
	}
}

func TestEmailProblem(t *testing.T) {
	for email, want := range map[string]string{
		"": "no email", "alice": "invalid", "a@@b.c": "invalid", "a@b..c": "invalid",
		"alice@b": "invalid", "a b@b.c": "invalid", "alice+git@example.com": "",
		"NO-REPLY@example.com": "no-reply", "123+alice@users.noreply.github.com": "no-reply",
		"alice@users.NoReply.github.com": "no-reply",
	} {
		if got := emailProblem(email); (got == "") != (want == "") || !strings.Contains(got, want) {
			t.Errorf("emailProblem(%q) = %q, want %q", email, got, want)
		}
	}
}

func TestIdentityAdvice(t *testing.T) {
	v := newCommitLog("abcdef0")
	v.Meta["author"] = "Alice <noreply@example.com> 99999999999999999999 +0000"
	v.Meta["committer"] = "Bob <bob@example.com> 1234567890 +0000"
	out := adviceOutput(t, func() {
		if _, ok := v.checkAuthorCommitter(&emailAdvice{}, nil); ok {
			t.Error("invalid timestamp and email accepted")
		}
	})
	for _, want := range []string{
		"Author: Alice <noreply@example.com>", "Committer: Bob <bob@example.com>",
		"Verify both identities if unexpected", "bad author date: bad timestamp",
		"git cat-file commit abcdef0", "too old commit date (committer date",
		"git show --no-patch --format=fuller abcdef0", "Fix: Amend your commit",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestSharedDateAdvice(t *testing.T) {
	v := newCommitLog("abcdef0")
	const overflow = "99999999999999999999"
	v.Meta["author"] = "Alice <alice@example.com> " + overflow + " +0000"
	for _, date := range []string{overflow, strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)} {
		v.Meta["committer"] = "Bob <bob@example.com> " + date + " +0000"
		out := adviceOutput(t, func() { v.checkAuthorCommitter(&emailAdvice{}, nil) })
		if !strings.Contains(out, "bad author date") || !strings.Contains(out, "bad committer date") ||
			strings.Count(out, "git cat-file commit abcdef0") != 1 ||
			strings.Contains(out, "git show --no-patch") != (date != overflow) {
			t.Errorf("unexpected date guidance for %s:\n%s", date, out)
		}
	}
}

func TestCommitIdentities(t *testing.T) {
	v := newCommitLog("abcdef0")
	ts := time.Now().Unix()
	now := strconv.FormatInt(ts, 10)
	author := commitIdentity{"Alice Smith <alice+git@example.com>", "alice+git@example.com", ts}
	committer := commitIdentity{"Bob <bob@example.org>", "bob@example.org", ts}
	v.Meta["author"] = author.raw + " " + now + " +0800"
	v.Meta["committer"] = committer.raw + " " + now + " -0500"
	v.Meta["parent"] = []string{"a", "b"}
	if info, ok := v.checkAuthorCommitter(&emailAdvice{}, nil); !ok || info != (commitInfo{author: author, committer: committer, isMerge: true}) {
		t.Fatalf("merge identities: %+v, valid=%t", info, ok)
	}
	v.Meta["parent"] = []string{"a"}
	v.Meta["author"] = "bad author"
	if info, ok := v.checkAuthorCommitter(&emailAdvice{}, nil); ok || info != (commitInfo{committer: committer}) {
		t.Fatalf("malformed author: %+v, valid=%t", info, ok)
	}
	v.Meta["author"] = author.raw + " 99999999999999999999"
	author.timestamp = -1
	if info, ok := v.checkAuthorCommitter(&emailAdvice{}, nil); ok || info.author != author {
		t.Fatalf("bad timestamp: %+v, valid=%t", info, ok)
	}
}

func TestCommitMsgDisplayWidth_utf8Punctuation(t *testing.T) {
	// U+201C LEFT DOUBLE QUOTATION MARK: 3 UTF-8 bytes, display width 1.
	const ldqm = "\u201c"
	line := strings.Repeat("a", 70) + ldqm + "b"
	if got, want := len(line), 74; got != want {
		t.Fatalf("len(line) = %d, want %d (byte length includes multibyte punct)", got, want)
	}
	if got, want := commitMsgDisplayWidth(line), 72; got != want {
		t.Fatalf("commitMsgDisplayWidth(line) = %d, want %d", got, want)
	}
}

func TestCommitEncodingValidator(t *testing.T) {
	for _, tc := range []struct {
		name, valid, invalid string
	}{
		{"UTF8", "中文\ufffd", "\xff"},
		{"us-ascii", "abc", "\x80"},
		{"GBK", strings.Repeat("\xd6\xd0", 1024), "\xd6"},
		{"gb2312", "\xd6\xd0", "\xff"},
		{"iso-8859-6", "\xc7", "\xa1"},
		{"cp1252", "\x80", "\x81"},
		{"UTF-16LE", "\xfd\xff", "\x00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			valid := commitEncodingValidator(tc.name)
			if valid == nil {
				t.Fatal("unsupported encoding")
			}
			if valid(tc.invalid) {
				t.Error("accepted malformed input")
			}
			if !valid(tc.valid) {
				t.Error("rejected valid input")
			}
		})
	}
	for _, name := range []string{"unknown-encoding", "UTF-7", "replacement"} {
		if commitEncodingValidator(name) != nil {
			t.Errorf("accepted unsupported encoding %q", name)
		}
	}
}

func TestWorkflowSubject(t *testing.T) {
	for _, tc := range []struct {
		subject             string
		workflowOnly, valid bool
	}{
		{"ci: check translations", true, true},
		{"", false, false},
		{"l10n: test\tcontrol", false, false},
		{"l10n: check translations", true, true},
		{"ci: check translations", false, false},
		{"ci:x", true, false},
		{"CI: x", true, false},
		{"ci:\tx", true, false},
		{"l10n:x", true, false},
		{"ci: x.", true, false},
		{"ci: é", true, false},
		{"ci: " + strings.Repeat("x", 70), true, false},
	} {
		v := newCommitLog("abcdef0")
		v.Msg = []string{tc.subject}
		if got := v.checkSubject(tc.workflowOnly); got != tc.valid {
			t.Errorf("subject %q workflowOnly=%t: got %t", tc.subject, tc.workflowOnly, got)
		}
	}
}
