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
