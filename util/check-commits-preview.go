package util

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"
)

// The upper bound leaves room for the workflow's comment wrapper.
// The lower bound always fits the notice, heading and longest result.
const (
	MinPreviewLimit = 128
	MaxPreviewLimit = 60_000
)
const previewNotice = "> Diagnostics truncated. See the full report for details.\n\n"

// MarkdownPreview collects complete sections while the full report streams
// to its normal destination. Section boundaries come from the renderer,
// never from headings that may also appear inside quoted diagnostics.
type MarkdownPreview struct {
	Path              string
	Limit             int
	mu                sync.Mutex
	sections          []string
	current           strings.Builder
	size              int
	started, overflow bool
	summaryNumber     int
	summaryBody       string
	text              string
}

// Preview output is rendered independently of the primary log writer.
func activePreview() *MarkdownPreview {
	if inv := reportingCheck.Load(); inv != nil {
		return inv.MarkdownPreview
	}
	return nil
}

func (p *MarkdownPreview) limit() int {
	if p.Limit == 0 {
		return MaxPreviewLimit
	}
	return p.Limit
}

func (p *MarkdownPreview) reset() {
	*p = MarkdownPreview{Path: p.Path, Limit: p.Limit, started: true}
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
	if p.size+n > p.limit() {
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
func (p *MarkdownPreview) setSummary(number int, body string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saveSection()
	p.started = false
	p.summaryNumber, p.summaryBody = number, body
}

// git-po's l10n.yml reads the last line with tail -n 1. Preserve status
// verbatim on that line even when truncating or omitting the summary.
func (p *MarkdownPreview) finish(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.started = false
	if p.summaryNumber == 0 {
		p.finishUnnumbered(status)
		return
	}
	body := p.summaryBody + status
	heading := fmt.Sprintf("### %d. Summary\n\n", p.summaryNumber)
	summarySize := utf8.RuneCountInString(heading) + utf8.RuneCountInString(body) + 1
	if !p.overflow && p.size+1+summarySize <= p.limit() {
		p.text = strings.Join(p.sections, "") + "\n" + heading + body + "\n"
		return
	}
	available := p.limit() - utf8.RuneCountInString(previewNotice)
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

// Unnumbered diagnostics form one indivisible section.
func (p *MarkdownPreview) finishUnnumbered(status string) {
	suffix := status + "\n"
	if p.overflow || p.size+utf8.RuneCountInString(suffix) > p.limit() {
		p.text = previewNotice + suffix
	} else {
		p.text = strings.Join(p.sections, "") + p.current.String() + suffix
	}
}

// String returns the completed preview, or an empty string in quiet mode.
func (p *MarkdownPreview) String() string { return p.text }
