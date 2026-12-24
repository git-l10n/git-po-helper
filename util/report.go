// Package util provides report and message utilities.
package util

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/mattn/go-isatty"
	log "github.com/sirupsen/logrus"
)

const (
	reportIndent        = "    "
	reportLevelWidth    = 7  // WARNING
	reportPromptWidth   = 10 // [zh_CN.po]
	reportMsgSep        = "  "
	reportBannerRuleLen = 36
)

// Continuation style for multi-line report messages.
const (
	// ReportContinuationPadding: continuation lines use space padding so only the message aligns.
	ReportContinuationPadding = 0
	// ReportContinuationRepeat: continuation lines repeat level and prompt on every line.
	ReportContinuationRepeat = 1
)

// ReportContinuationStyle selects how continuation lines are rendered (default: Padding).
var ReportContinuationStyle = ReportContinuationRepeat

var (
	colorReset  = ""
	colorInfo   = ""
	colorWarn   = ""
	colorError  = ""
	colorPrompt = ""
	colorBold   = ""
)

type diagnosticOutput struct {
	io.Writer
	terminal *os.File
}

// beginCheck scopes both CLI checks, including setup failures. A resolved
// commit range can subsequently redirect findings with startReport.
func (inv *CheckInvocation) beginCheck() func() {
	logger := log.StandardLogger()
	out, formatter := logger.Out, logger.Formatter
	errors := executionLog().Out
	reset, info, warn := colorReset, colorInfo, colorWarn
	failure, prompt, bold := colorError, colorPrompt, colorBold
	inv.SummaryShown = false
	inv.poReport = nil
	inv.errorTarget = diagnosticOutput{os.Stderr, os.Stderr}
	inv.reportTarget = inv.errorTarget
	restore := inv.trackWarnings()
	log.SetOutput(errors)
	refreshReportColors()
	return func() {
		restore()
		log.SetOutput(out)
		log.SetFormatter(formatter)
		colorReset, colorInfo, colorWarn = reset, info, warn
		colorError, colorPrompt, colorBold = failure, prompt, bold
		inv.reportTarget, inv.errorTarget = diagnosticOutput{}, diagnosticOutput{}
	}
}

func reportOutput() diagnosticOutput {
	return outputFor(CheckPassed)
}

func outputFor(result CheckResult) diagnosticOutput {
	if inv := reportingCheck.Load(); inv != nil {
		target := inv.reportTarget
		if result == CheckError {
			target = inv.errorTarget
		}
		if target.Writer != nil {
			return target
		}
	}
	return diagnosticOutput{os.Stderr, os.Stderr}
}

func refreshReportColors() { reportOutput().refreshReportColors() }
func (out diagnosticOutput) refreshReportColors() {
	setReportColors(isatty.IsTerminal(out.terminal.Fd()))
}

func setReportColors(terminal bool) {
	if terminal && !markdownPrimary() {
		colorReset = "\033[0m"
		colorInfo = "\033[36m"
		colorWarn = "\033[33m"
		colorError = "\033[31m"
		colorPrompt = "\033[35m"
		colorBold = "\033[1m"
	} else {
		colorReset = ""
		colorInfo = ""
		colorWarn = ""
		colorError = ""
		colorPrompt = ""
		colorBold = ""
	}
}

func levelColor(l log.Level) string {
	switch l {
	case log.InfoLevel, log.DebugLevel:
		return colorInfo
	case log.WarnLevel:
		return colorWarn
	case log.ErrorLevel, log.FatalLevel, log.PanicLevel:
		return colorError
	case SectionLevelNotice:
		return colorInfo // same as info; or use distinct color
	default:
		return colorWarn
	}
}

func levelLabelPadded(l log.Level) string {
	var s string
	switch l {
	case log.InfoLevel:
		s = "INFO"
	case log.DebugLevel:
		s = "DEBUG"
	case log.WarnLevel:
		s = "WARNING"
	case log.ErrorLevel, log.FatalLevel, log.PanicLevel:
		s = "ERROR"
	default:
		s = "WARNING"
	}
	if len(s) < reportLevelWidth {
		s += strings.Repeat(" ", reportLevelWidth-len(s))
	}
	return s
}

// SectionLevelNotice Section level for banner (in addition to log.Level). Notice is between Info and Warn.
const SectionLevelNotice = log.Level(6)

// Section icon options (pick one per level; current choice in sectionIcon):
//
//	Info:   ℹ (U+2139)  ● ◆ ℹ️ ⓘ
//	Warn:   ⚠ (U+26A0)  ▲ ⚡
//	Error:  ✖ (U+2716)  ✗ ❌ ■
//	Notice: ※ (U+203B)  ◉ 🔔 📢
func sectionIcon(l log.Level) string {
	switch l {
	case log.InfoLevel:
		return "ℹ️"
	case log.WarnLevel:
		return "⚠️"
	case log.ErrorLevel, log.FatalLevel, log.PanicLevel:
		return "❌"
	case SectionLevelNotice:
		return "🔔"
	default:
		return "💡"
	}
}

func formatPromptField(prompt string) string {
	if prompt == "" {
		return ""
	}
	if len(prompt) < reportPromptWidth {
		return prompt + strings.Repeat(" ", reportPromptWidth-len(prompt))
	}
	return prompt
}

// messageStartColumnWidth is the visual width from the end of the level label to the
// start of the message text (after reportMsgSep), used to align continuation lines.
func messageStartColumnWidth(prompt string) int {
	if prompt == "" {
		return reportLevelWidth + len(reportMsgSep)
	}
	return reportLevelWidth + 1 + commitMsgDisplayWidth(formatPromptField(prompt)) + len(reportMsgSep)
}

// ReportSeverityIcons enables severity markers for check-commits.
var ReportSeverityIcons bool

func SeverityPrefix(level log.Level) string {
	if ReportSeverityIcons && (level == log.WarnLevel || level == log.ErrorLevel) {
		return sectionIcon(level) + " "
	}
	return ""
}

type reportLineStyle int

const (
	reportNested reportLineStyle = iota
	reportStandalone
	reportContinuation
)

// A titled diagnostic already has a severity icon on its banner.
func findingStyle(withBanner bool) reportLineStyle {
	if withBanner {
		return reportNested
	}
	return reportStandalone
}

func (out diagnosticOutput) writeReportLine(level log.Level, prompt, line string, style reportLineStyle) {
	NoteReportLevel(level)
	prompt = diagnosticLine(prompt)
	line = diagnosticLine(line)
	if markdownPrimary() || activePreview() != nil {
		if style == reportStandalone {
			fmt.Fprintf(out.markdownOutput(), "\n%s**%s** ", SeverityPrefix(level), strings.TrimSpace(levelLabelPadded(level)))
		} else {
			fmt.Fprint(out.markdownOutput(), "- ")
			// Direct checks can mix levels under a single syntax or
			// compatibility banner. Preserve the level of each finding.
			if inv := reportingCheck.Load(); inv != nil && inv.poReport != nil {
				fmt.Fprintf(out.markdownOutput(), "**%s** ", strings.TrimSpace(levelLabelPadded(level)))
			}
		}
		if prompt != "" {
			location, core := strings.CutSuffix(strings.TrimSpace(prompt), coreSuffix)
			label := mdCode(location)
			if core {
				label += coreSuffix
			}
			fmt.Fprint(out.markdownOutput(), label+" ")
		}
		fmt.Fprintln(out.markdownOutput(), mdText(line))
		if markdownPrimary() {
			return
		}
	}
	out.writePlainLine(level, prompt, line, style)
}

func (out diagnosticOutput) writePlainLine(level log.Level, prompt, line string, style reportLineStyle) {
	if ReportSeverityIcons {
		prompt, line = runnerText(prompt), runnerText(line)
	}
	lc := levelColor(level)
	pc := colorPrompt
	rs := colorReset
	levelStr := levelLabelPadded(level)
	promptFmt := formatPromptField(prompt)

	var b strings.Builder
	if marker := SeverityPrefix(level); style == reportStandalone && marker != "" {
		b.WriteString(" " + marker)
	} else {
		b.WriteString(reportIndent)
	}
	if style == reportContinuation {
		b.WriteString(strings.Repeat(" ", messageStartColumnWidth(prompt)))
		b.WriteString(line)
	} else {
		b.WriteString(lc)
		b.WriteString(colorBold)
		b.WriteString(levelStr)
		b.WriteString(rs)
		if promptFmt != "" {
			b.WriteString(" ")
			b.WriteString(pc)
			b.WriteString(promptFmt)
			b.WriteString(rs)
		}
		b.WriteString(reportMsgSep)
		b.WriteString(line)
	}
	fmt.Fprintln(out, b.String())
}

func reportBanner(level log.Level, title string) {
	reportMu.Lock()
	defer reportMu.Unlock()
	reportOutput().reportSectionStart(level, title)
}

// reportSectionStart prints a banner while the caller holds reportMu.
func (out diagnosticOutput) reportSectionStart(level log.Level, title string) {
	out.refreshReportColors()
	if markdownPrimary() || activePreview() != nil {
		out.mdBanner(level, title)
		if markdownPrimary() {
			return
		}
	}
	icon := sectionIcon(level)
	lc := levelColor(level)
	rs := colorReset
	if ReportSeverityIcons {
		title = runnerText(title)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = strings.Repeat("·", reportBannerRuleLen)
	}
	fmt.Fprintf(out, "%s%s%s%s %s\n", lc, colorBold, icon, rs, title)
}

// ReportSection prints a titled section for one or more message lines (errs variadic, last).
// Order: section title, ok, success level when ok, prompt, lines.
// If ok is false, lines use ERROR; if ok, successLevel is INFO or WARN (else treated as WARN).
// Example: ReportSection("Locale name", false, log.InfoLevel, prompt, err.Error()).
func ReportSection(sectionTitle string, ok bool, successLevel log.Level, prompt string, errs ...string) {
	sl := successLevel
	if sl != log.InfoLevel && sl != log.WarnLevel {
		sl = log.WarnLevel
	}
	level := log.ErrorLevel
	if ok {
		level = sl
	}
	reportOutput().reportResultMessages(sectionTitle, level, prompt, errs, true)
}

// ReportDiagnostic filters the entire section at the active log level.
// Pass an empty title for a follow-up hint with its own visibility.
func ReportDiagnostic(title string, level log.Level, prompt string, messages ...string) {
	if log.IsLevelEnabled(level) {
		reportOutput().reportResultMessages(title, level, prompt, messages, title != "")
	}
}

type diagnostic struct {
	Message string
	Details []diagnosticDetail
	Line    int // Optional one-based catalog line for this finding.
}

// The first line follows Label. Use an empty first line for a block.
type diagnosticDetail struct {
	Label string
	Lines []string
}

// A top-level check owns one history. Only include the target when the
// remedy depends on it, so a new commit can still share generic advice.
type adviceKey struct {
	rule, condition, target string
}

type adviceHistory map[adviceKey]bool

func (h *adviceHistory) report(key adviceKey, title string, level log.Level, visibility reportVisibility, prompt string, findings []diagnostic, full, brief []diagnosticDetail) {
	details := full
	if (*h)[key] {
		details = brief
	}
	if !reportDiagnostics(title, level, visibility, prompt, findings, details...) || (*h)[key] {
		return
	}
	for _, detail := range full {
		if len(detail.Lines) == 0 {
			continue
		}
		if *h == nil {
			*h = make(adviceHistory)
		}
		(*h)[key] = true
		return
	}
}

// Keep sections together and protect the shared terminal color state.
var reportMu sync.Mutex

type reportVisibility bool

const (
	reportAlways   reportVisibility = true // ReportSection
	reportFiltered reportVisibility = false
)

var reportURL = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s<>"]+`)
var reportUserinfo = regexp.MustCompile(`://[^/?#\s<>"]*@`)

func diagnosticLine(s string) string {
	s = reportURL.ReplaceAllStringFunc(s, func(raw string) string {
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			raw = raw[:i]
		}
		// One token may contain several URLs, even inside another URL's path.
		return reportUserinfo.ReplaceAllString(raw, "://")
	})
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		}
	}
	return b.String()
}

// shellPath is for a single POSIX shell argument, not a Make assignment.
func shellPath(path string) string {
	if path == "" || !utf8.ValidString(path) || diagnosticLine(path) != path {
		return "<path>"
	}
	if strings.HasPrefix(path, "-") {
		path = "./" + path
	}
	return "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}

func (out diagnosticOutput) writeDetails(level log.Level, prompt string, details []diagnosticDetail) {
	if markdownPrimary() || activePreview() != nil {
		out.mdDetails(details)
		if markdownPrimary() {
			return
		}
	}
	for _, detail := range details {
		for i, line := range detail.Lines {
			if detail.Label != "" {
				switch {
				case i == 0:
					line = strings.TrimRight(detail.Label+": "+line, " ")
				case line != "":
					line = "  " + line
				}
			}
			out.writePlainLine(level, prompt, diagnosticLine(line), reportContinuation)
		}
	}
}

func reportResultMessages(title string, level log.Level, prompt string, errs []string, withBanner bool) {
	reportOutput().reportResultMessages(title, level, prompt, errs, withBanner)
}

func reportDiagnostics(title string, level log.Level, visibility reportVisibility, prompt string, findings []diagnostic, advice ...diagnosticDetail) bool {
	return reportOutput().reportDiagnostics(title, level, visibility, prompt, findings, advice...)
}

// reportDiagnostics returns whether the section was displayed.
func (out diagnosticOutput) reportDiagnostics(title string, level log.Level, visibility reportVisibility, prompt string, findings []diagnostic, advice ...diagnosticDetail) bool {
	if visibility == reportFiltered && !log.IsLevelEnabled(level) {
		return false
	}
	reportMu.Lock()
	defer reportMu.Unlock()
	shown := false
	var location string
	for _, finding := range findings {
		if finding.Message == "" {
			continue
		}
		if !shown {
			if title != "" {
				out.reportSectionStart(level, diagnosticLine(title))
			} else {
				out.refreshReportColors()
			}
			shown = true
		}
		location = promptAtLine(prompt, finding.Line)
		if width := commitMsgDisplayWidth(location); location != "" && width < reportPromptWidth {
			location += strings.Repeat(" ", reportPromptWidth-width)
		}
		out.writeReportLine(level, location, diagnosticLine(finding.Message), findingStyle(title != ""))
		out.writeDetails(level, location, finding.Details)
	}
	if shown {
		out.writeDetails(level, location, advice)
	}
	return shown
}

// Adapt existing callers that already supply indented continuation lines.
func reportFindings(title string, level log.Level, findings []string, advice ...string) {
	var items []diagnostic
	for _, finding := range findings {
		lines := strings.Split(finding, "\n")
		items = append(items, diagnostic{Message: lines[0], Details: []diagnosticDetail{{Lines: lines[1:]}}})
	}
	reportDiagnostics(title, level, reportFiltered, "", items, diagnosticDetail{Lines: advice})
}

func (out diagnosticOutput) reportResultMessages(sectionTitle string, level log.Level, prompt string, errs []string, withBanner bool) {
	if len(errs) == 0 {
		return
	}
	reportMu.Lock()
	defer reportMu.Unlock()
	out.refreshReportColors()
	if withBanner {
		out.reportSectionStart(level, sectionTitle)
	}

	firstLine := true
	for _, err := range errs {
		if err == "" {
			out.writeReportLine(level, prompt, "", findingStyle(withBanner))
			firstLine = true
			continue
		}
		lines := strings.Split(err, "\n")
		for _, line := range lines {
			if line == "" {
				out.writeReportLine(level, prompt, "", findingStyle(withBanner))
				firstLine = true
				continue
			}
			style := findingStyle(withBanner)
			if !firstLine && ReportContinuationStyle == ReportContinuationPadding {
				style = reportContinuation
			}
			out.writeReportLine(level, prompt, line, style)
			firstLine = false
		}
	}
}
