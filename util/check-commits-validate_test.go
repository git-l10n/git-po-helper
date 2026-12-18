package util

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCommitIdentities(t *testing.T) {
	v := newCommitLog("abcdef0")
	now := strconv.FormatInt(time.Now().Unix(), 10)
	author := commitIdentity{"Alice Smith <alice+git@example.com>", "alice+git@example.com"}
	committer := commitIdentity{"Bob <bob@example.org>", "bob@example.org"}
	v.Meta["author"] = author.raw + " " + now + " +0800"
	v.Meta["committer"] = committer.raw + " " + now + " -0500"
	v.Meta["parent"] = []string{"a", "b"}
	if info, ok := v.checkAuthorCommitter(); !ok || info != (commitInfo{author, committer, true}) {
		t.Fatalf("merge identities: %+v, valid=%t", info, ok)
	}
	v.Meta["parent"] = []string{"a"}
	v.Meta["author"] = "bad author"
	if info, ok := v.checkAuthorCommitter(); ok || info != (commitInfo{committer: committer}) {
		t.Fatalf("malformed author: %+v, valid=%t", info, ok)
	}
	v.Meta["author"] = author.raw + " 99999999999999999999"
	if info, ok := v.checkAuthorCommitter(); ok || info.author != author {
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
