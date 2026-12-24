package util

import (
	"strings"
	"testing"
)

func TestMarkdownTable(t *testing.T) {
	table := newReportTable("lr", "语言", "Total")
	table.add("中文", 123)
	table.add("⚠️", 4)
	table.add("\x1b[31m❌\x1b[0m", 5)
	want := "| 语言 | Total |\n|------|------:|\n| 中文 |   123 |\n| ⚠️   |     4 |\n| \x1b[31m❌\x1b[0m   |     5 |\n"
	if got := table.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	table.add("a|b\nc", 11)
	if !strings.Contains(table.String(), "a\\|b c") {
		t.Fatal(table.String())
	}
}

func TestMarkdownDelimiters(t *testing.T) {
	if got := mdCode("`x`"); got != "`` `x` ``" {
		t.Error(got)
	}
	if got := mdCode("x\n### 1. Commit checks"); strings.Contains(got, "\n") {
		t.Error(got)
	}
	got := mdBlock([]string{"```", "### 2. Summary", "⚠️ **WARNING**"})
	if got != "````text\n```\n### 2. Summary\n⚠️ **WARNING**\n````" {
		t.Error(got)
	}
}

func TestMarkdownSummaryAlignment(t *testing.T) {
	table := newReportTable("ll", "Check", "Result")
	table.add("Translation regressions", "79 warnings")
	table.add("语言", "12")
	lines := strings.Split(strings.TrimSpace(table.String()), "\n")
	for _, line := range lines {
		fields := strings.Split(line, "|")
		if len(fields) != 4 || tableWidth(fields[1]) != 25 || tableWidth(fields[2]) != 13 {
			t.Errorf("misaligned row %q", line)
		}
	}
}

func TestRunnerText(t *testing.T) {
	for input, want := range map[string]string{
		"  ::ErRoR file=x::oops":     "  \\x3a:ErRoR file=x::oops",
		"text\n\t::stop-commands::x": "text\n\t\\x3a:stop-commands::x",
		"a ##[warning]b":             "a ##\\x5bwarning]b",
		"::1":                        "::1",
		"std::string [::1]":          "std::string [::1]",
	} {
		if got := runnerText(input); got != want || runnerText(got) != got {
			t.Errorf("%q -> %q, want %q", input, got, want)
		}
	}
}

func TestMarkdownMixedProse(t *testing.T) {
	input := "See #123 @org/team https://user:pass@example.org/@me/a_b?secret #42 <b> ![img](x) a@b.org"
	want := "See #123 `@org/team` https://example.org/@me/a_b #42 `<b>` `![img](x)` `a@b.org`"
	if got := mdText(input); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := mdText("### heading\n::error::x"); strings.Contains(got, "\n") || !strings.HasPrefix(got, "`###`") {
		t.Error(got)
	}
}
