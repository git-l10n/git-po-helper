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
	for _, limit := range []int{MinPreviewLimit, 513, MaxPreviewLimit} {
		for _, extra := range []int{0, 1} {
			p := MarkdownPreview{Limit: limit}
			p.reset()
			p.begin()
			body := strings.Repeat("🌐", limit-utf8.RuneCountInString(first+summary)+extra)
			io.WriteString(&p, "\033[1m"+first+"\033[0m")
			io.WriteString(&p, body)
			p.setSummary(2, "")
			p.finish(status)
			want := first + body + summary
			if extra > 0 {
				want = previewNotice + summary[1:]
			}
			if got := p.String(); got != want || utf8.RuneCountInString(got) > limit {
				t.Errorf("extra=%d: got %d characters, want %d", extra, utf8.RuneCountInString(got), utf8.RuneCountInString(want))
			}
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
	io.WriteString(&p, strings.Repeat("x", MaxPreviewLimit))
	p.begin()
	io.WriteString(&p, "\n### 3. Translation statistics\n\n")
	p.setSummary(4, strings.Repeat("failure\n", MaxPreviewLimit))
	p.finish(status)
	if got, want := p.String(), first+"\n"+previewNotice+"### 4. Summary\n\n"+status+"\n"; got != want {
		t.Fatalf("preview: %.300q", got)
	}
}

func TestPreviewUnnumberedLimit(t *testing.T) {
	const status = "✅ Result: PASSED WITH WARNINGS"
	p := MarkdownPreview{Limit: MinPreviewLimit}
	for _, extra := range []int{0, 1} {
		p.reset()
		line := strings.Repeat("译", MinPreviewLimit-utf8.RuneCountInString(status)-2+extra) + "\n"
		io.WriteString(&p, line)
		p.finish(status)
		if extra > 0 {
			line = previewNotice
		}
		if got := p.String(); got != line+status+"\n" {
			t.Errorf("extra=%d: %q", extra, got)
		}
	}
}
