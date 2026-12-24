package util

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

const previewLimit = 60_000
const previewNotice = "> Diagnostics truncated. See the full report for details.\n\n"

// MarkdownPreview collects complete sections while the full report streams
// to its normal destination. Section boundaries come from the renderer,
// never from headings that may also appear inside quoted diagnostics.
type MarkdownPreview struct {
	mu                sync.Mutex
	sections          []string
	current           strings.Builder
	size              int
	started, overflow bool
	text              string
}

func (p *MarkdownPreview) capture() func() {
	*p = MarkdownPreview{}
	out := log.StandardLogger().Out
	log.SetOutput(io.MultiWriter(out, p))
	return func() { log.SetOutput(out) }
}

func (p *MarkdownPreview) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started || p.overflow {
		return len(b), nil
	}
	line := b
	if reportSGR.Match(b) {
		line = reportSGR.ReplaceAll(b, nil)
	}
	n := utf8.RuneCount(line)
	if p.size+n > previewLimit {
		p.overflow = true
		p.current.Reset()
	} else {
		p.size += n
		p.current.Write(line)
	}
	return len(b), nil
}

// Each section after the first includes its leading blank line.
func (p *MarkdownPreview) begin() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saveSection()
	p.started = true
}

func (p *MarkdownPreview) saveSection() {
	if p.started && !p.overflow {
		p.sections = append(p.sections, p.current.String())
		p.current.Reset()
	}
}

// The summary is already available as a whole, even if we stopped
// buffering a large diagnostic earlier. Never split its failure list.
func (p *MarkdownPreview) finish(number int, body, status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saveSection()
	p.started = false
	heading := fmt.Sprintf("### %d. Summary\n\n", number)
	summarySize := utf8.RuneCountInString(heading) + utf8.RuneCountInString(body) + 1
	if !p.overflow && p.size+1+summarySize <= previewLimit {
		p.text = strings.Join(p.sections, "") + "\n" + heading + body + "\n"
		return
	}
	available := previewLimit - utf8.RuneCountInString(previewNotice)
	if summarySize > available {
		body = status
	}
	summary := heading + body + "\n"
	available -= utf8.RuneCountInString(summary) + 1
	var b strings.Builder
	for _, section := range p.sections {
		available -= utf8.RuneCountInString(section)
		if available < 0 {
			break
		}
		b.WriteString(section)
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString(previewNotice)
	b.WriteString(summary)
	p.text = b.String()
}

// String returns an empty preview when no numbered summary was emitted.
func (p *MarkdownPreview) String() string { return p.text }
