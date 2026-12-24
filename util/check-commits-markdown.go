package util

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Table cells are single lines. Measure the printed Markdown, including
// escape characters, so delimiters also align in a terminal.
type reportTable struct {
	plain  bool
	rows   [][]string
	widths []int
	right  []bool
}

var cellEscapes = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ", "\\|", "\\\\x7c", "|", "\\|")
var reportSGR = regexp.MustCompile("\x1b\\[[0-9;]*m")

func tableWidth(s string) int {
	plain := reportSGR.ReplaceAllString(s, "")
	// The warning symbol uses the emoji presentation selector.
	return commitMsgDisplayWidth(strings.ReplaceAll(plain, "⚠️", "")) + 2*strings.Count(plain, "⚠️")
}

type reportFormat bool

const (
	markdown  reportFormat = false
	plainText reportFormat = true
)

func (f reportFormat) code(s string) string {
	if f == plainText {
		return runnerText(diagnosticLine(s))
	}
	return mdCode(s)
}
func (f reportFormat) bold(s string) string {
	if f == plainText {
		return s
	}
	return "**" + s + "**"
}

func (f reportFormat) table(alignment string, header ...string) *reportTable {
	t := &reportTable{plain: f == plainText, widths: make([]int, len(header)), right: make([]bool, len(header))}
	for i := range header {
		t.right[i] = alignment[i] == 'r'
	}
	t.append(header)
	return t
}

func (t *reportTable) add(values ...any) {
	cells := make([]string, len(values))
	for i, v := range values {
		cells[i] = fmt.Sprint(v)
	}
	t.append(cells)
}

func (t *reportTable) append(cells []string) {
	for i, s := range cells {
		if !t.plain {
			s = cellEscapes.Replace(s)
		}
		cells[i] = s
		t.widths[i] = max(3, t.widths[i], tableWidth(s))
	}
	t.rows = append(t.rows, cells)
}

func (t *reportTable) String() string {
	var b strings.Builder
	for n, row := range t.rows {
		if t.plain {
			for i, s := range row {
				if i > 0 {
					b.WriteString("  ")
				}
				pad := strings.Repeat(" ", t.widths[i]-tableWidth(s))
				if t.right[i] {
					b.WriteString(pad + s)
				} else {
					b.WriteString(s)
					if i < len(row)-1 {
						b.WriteString(pad)
					}
				}
			}
			b.WriteByte('\n')
			continue
		}
		b.WriteByte('|')
		for i, s := range row {
			pad := strings.Repeat(" ", t.widths[i]-tableWidth(s))
			if t.right[i] {
				b.WriteString(" " + pad + s + " |")
			} else {
				b.WriteString(" " + s + pad + " |")
			}
		}
		b.WriteByte('\n')
		if n == 0 {
			b.WriteByte('|')
			for i, w := range t.widths {
				b.WriteString(strings.Repeat("-", w+1))
				if t.right[i] {
					b.WriteByte(':')
				} else {
					b.WriteByte('-')
				}
				b.WriteByte('|')
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// Use a delimiter longer than any run of backticks in the input.
func backticks(s string, minimum int) string {
	n := 0
	for _, c := range s {
		if c == '`' {
			n++
			minimum = max(minimum, n+1)
		} else {
			n = 0
		}
	}
	return strings.Repeat("`", minimum)
}

// The workflow filters folding tags even inside literal code. Escape
// those openers here so its filter cannot rewrite the excerpt again.
var foldTag = regexp.MustCompile(`(?i)<(/?(?:details|summary)\b)`)

func mdLiteral(s string) string {
	return foldTag.ReplaceAllString(runnerText(diagnosticLine(s)), "\\x3c$1")
}

func mdCode(s string) string {
	s = mdLiteral(s)
	delim := backticks(s, 1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		s = " " + s + " "
	}
	return delim + s + delim
}

func mdBlock(lines []string) string {
	clean := make([]string, len(lines))
	for i, line := range lines {
		clean[i] = mdLiteral(line)
	}
	body := strings.Join(clean, "\n")
	fence := backticks(body, 3)
	return fence + "text\n" + body + "\n" + fence
}

// ReportLogMessage protects interpolated log messages in numbered reports.
func ReportLogMessage(prefix, message string) string {
	if p := activePreview(); p != nil {
		fmt.Fprintln(p, prefix+mdText(strings.TrimSuffix(message, "\n")))
	}
	return prefix + reportMessage(message)
}

func reportMessage(message string) string {
	if !markdownPrimary() {
		if ReportSeverityIcons {
			return runnerText(diagnosticLine(strings.TrimSuffix(message, "\n")))
		}
		return message
	}
	return mdText(strings.TrimSuffix(message, "\n"))
}

// Only the primary report uses this switch. Previews always use Markdown.
// Other commands share the diagnostic writers but retain their own layout.
func markdownPrimary() bool {
	inv := reportingCheck.Load()
	return inv != nil && inv.ReportFormat == "markdown"
}

// Send Markdown diagnostics directly to each interested destination.
func (out diagnosticOutput) markdownOutput() io.Writer {
	if p := activePreview(); p != nil {
		if !markdownPrimary() {
			return p
		}
		return io.MultiWriter(out, p)
	}
	return out
}

func (out diagnosticOutput) mdBanner(level log.Level, title string) {
	label := strings.TrimSpace(levelLabelPadded(level))
	fmt.Fprintf(out.markdownOutput(), "\n%s%s **%s — %s**%s\n\n", levelColor(level), sectionIcon(level), label, mdText(title), colorReset)
}

func (out diagnosticOutput) mdDetails(details []diagnosticDetail) {
	var block []string
	flush := func() {
		if len(block) > 0 {
			fmt.Fprintf(out.markdownOutput(), "\n%s\n\n", mdBlock(block))
			block = nil
		}
	}
	for _, d := range details {
		if len(d.Lines) == 0 {
			continue
		}
		if d.Label != "" && d.Lines[0] == "" {
			block = append(block, d.Label+":")
			block = append(block, d.Lines[1:]...)
			continue
		}
		flush()
		for i, line := range d.Lines {
			label := d.Label
			if i != 0 {
				label = ""
			}
			if label == "" {
				switch key, value, _ := strings.Cut(line, ": "); key {
				case "Fix", "Note", "See", "Commits", "Peak", "Reason", "Impact":
					if value != "" {
						label, line = key, value
					}
				}
			}
			if line == "" {
				continue
			}
			if label == "Translation" {
				fmt.Fprintf(out.markdownOutput(), "- **Translation:** %s\n", mdCode(line))
			} else if label != "" {
				fmt.Fprintf(out.markdownOutput(), "- **%s:** %s\n", label, mdText(line))
			} else {
				fmt.Fprintln(out.markdownOutput(), "- "+mdText(line))
			}
		}
	}
	flush()
}

// The runner trims leading whitespace for :: commands, but looks for
// legacy ##[ commands anywhere, including inside Markdown code blocks.
var runnerStart = regexp.MustCompile(`(?m)((?:^|\r)[\t\f\v\r\p{Z}\x{0085}]*)::([^\r\n]*?::)`)

func runnerText(s string) string {
	s = strings.ReplaceAll(s, "##[", "##\\x5b")
	return runnerStart.ReplaceAllString(s, "$1\\x3a:$2")
}

var proseWord = regexp.MustCompile(`\S+`)
var listMarker = regexp.MustCompile("^(?:#+|[-+]+|[0-9]{1,9}[.)])$")

// Keep unrelated references and bare URLs linkable on mixed lines.
// Quote whole words so adjacent Markdown delimiters cannot combine.
func mdText(s string) string {
	s = runnerText(diagnosticLine(s))
	return proseWord.ReplaceAllStringFunc(s, func(word string) string {
		if strings.HasPrefix(word, "https://") || strings.HasPrefix(word, "http://") {
			if !strings.ContainsAny(word, "<>[]*~`|\\") {
				return word
			}
		}
		if strings.HasPrefix(word, ">") || strings.ContainsAny(word, "<[]*_~`|\\@&") || listMarker.MatchString(word) {
			return mdCode(word)
		}
		return word
	})
}
