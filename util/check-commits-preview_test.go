package util

import (
	"io"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPreviewLimit(t *testing.T) {
	const first = "### 1. Commit checks\n\n"
	const status = "✅ Result: PASSED WITH WARNINGS"
	const summary = "\n### 2. Summary\n\n" + status + "\n"
	for _, extra := range []int{0, 1} {
		var p MarkdownPreview
		p.begin()
		body := strings.Repeat("译", previewLimit-utf8.RuneCountInString(first+summary)+extra)
		io.WriteString(&p, "\033[1m"+first+"\033[0m")
		io.WriteString(&p, body)
		p.finish(2, status, status)
		want := first + body + summary
		if extra > 0 {
			want = previewNotice + summary[1:]
		}
		if got := p.String(); got != want || utf8.RuneCountInString(got) > previewLimit {
			t.Errorf("extra=%d: got %d characters, want %d", extra, utf8.RuneCountInString(got), utf8.RuneCountInString(want))
		}
	}
}

func TestPreviewOnlyWholeSections(t *testing.T) {
	const first = "### 1. Commit checks\n\n````text\n### 2. Summary\n```\n````\n"
	const status = "❌ Result: FAILED"
	var p MarkdownPreview
	p.begin()
	io.WriteString(&p, first)
	p.begin()
	io.WriteString(&p, "\n### 2. File checks\n\n| File |\n| --- |\n")
	io.WriteString(&p, strings.Repeat("x", previewLimit))
	p.begin()
	io.WriteString(&p, "\n### 3. Translation statistics\n\n")
	p.finish(4, strings.Repeat("failure\n", previewLimit)+status, status)
	if got, want := p.String(), first+"\n"+previewNotice+"### 4. Summary\n\n"+status+"\n"; got != want {
		t.Fatalf("preview: %.300q", got)
	}
}
