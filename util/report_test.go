package util

import (
	"io"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestTypoAdviceByRule(t *testing.T) {
	x, y := []string{"X", "one"}, []string{"X", "two"}
	for _, verbose := range []bool{false, true} {
		items := make([]diagnostic, 4)
		fixes := []patternFix{{0, "A", x}, {1, "B", x}, {2, "A", x}, {3, "A", y}}
		attachPatternFixes(items, fixes, verbose)
		for i, item := range items {
			want := []diagnosticDetail{{"Fix", x}}
			if i == 0 && !verbose {
				want = nil
			} else if i == 3 {
				want[0].Lines = y
			}
			if !reflect.DeepEqual(item.Details, want) {
				t.Errorf("verbose=%v, issue %d: got %v, want %v", verbose, i, item.Details, want)
			}
		}
	}
	items := make([]diagnostic, 1)
	attachPatternFixes(items, []patternFix{{0, "", x}, {0, "", x}}, false)
	if len(items[0].Details) != 2 {
		t.Fatal("merged suggestions with no known rule")
	}
}

func TestTypoReportLocation(t *testing.T) {
	entry := &GettextEntry{MsgID: "a", MsgIDPlural: "b", MsgStr: []string{"a", "a"}}
	for i, prefix := range []string{"msgstr[0] ", "msgstr[1] "} {
		entry.EntryLocation = i * 123
		group := typoGroup{form: newTypoForm("fr", entry, i), issues: []typoIssue{
			{message: "one"}, {message: "two"},
		}}
		for j, item := range group.diagnostics() {
			want := []string{"[fr.po]", "[fr.po:123]"}[i]
			if promptAtLine("[fr.po]", item.Line) != want || item.Message != prefix+group.issues[j].message {
				t.Errorf("unexpected location or form: %+v", item)
			}
		}
	}
}

func TestDiagnosticLayout(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.ErrorLevel)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	stderr := os.Stderr
	defer func() { os.Stderr = stderr; refreshReportColors() }()
	os.Stderr = w
	prompt := "[翻译.po@abcdef0]"
	items := []diagnostic{
		{},
		{Message: "one\nERROR\x1b[31m", Details: []diagnosticDetail{
			{"Source", []string{"", "first", "", "  Fix: fake"}},
			{"Empty", nil},
		}},
		{Message: "two"},
	}
	fix := diagnosticDetail{"Fix", []string{"Run", "git status"}}
	if reportDiagnostics("hidden", log.WarnLevel, reportFiltered, prompt, items, fix) ||
		reportDiagnostics("empty", log.ErrorLevel, reportAlways, "", items[:1], fix) ||
		!reportDiagnostics("test", log.WarnLevel, reportAlways, prompt, items, fix) {
		t.Fatal("wrong visibility")
	}
	colorError, colorReset = "\033[31m", "\033[0m"
	reportOutput().writeReportLine(log.ErrorLevel, "", "colored", reportNested)
	w.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	head := "    WARNING " + prompt + "  "
	pad := strings.Repeat(" ", 31)
	want := "⚠️ test\n" + head + "one\\nERROR\\x1b[31m\n" +
		pad + "Source:\n" + pad + "  first\n" + pad + "\n" + pad + "    Fix: fake\n" +
		head + "two\n" + pad + "Fix: Run\n" + pad + "  git status\n" +
		"    \033[31mERROR  \033[0m  colored\n"
	if string(data) != want {
		t.Fatalf("got %q, want %q", data, want)
	}
}

func TestDiagnosticData(t *testing.T) {
	url := "https://SECRET:SECRET@example.org/x?token=SECRET#SECRET"
	const adjacent = "https://one.example/path,https://user:FIRST@two.example/p/https://SECOND@three.example"
	const safe = "https://one.example/path,https://two.example/p/https://three.example"
	if diagnosticLine(adjacent+" "+adjacent) != safe+" "+safe || diagnosticLine(safe) != safe {
		t.Fatal("incorrect redaction of adjacent or nested URLs")
	}
	if got := diagnosticLine(url + " " + url + "\r\t"); got != "https://example.org/x https://example.org/x\\r\\t" {
		t.Fatal("unsafe URL or control characters")
	}
	for _, bad := range []string{url, "path\n", "tab\t", "a\rb", "\x1b"} {
		if shellPath(bad) != "<path>" {
			t.Fatal("unsafe argument")
		}
	}
	for _, name := range []string{"po/my translation.po", "po/it's.po", "po/-example.po", "-example.po", "po/$(example).po"} {
		script := "example(){ echo expanded; }; capture(){ test $# = 1 && printf %s \"$1\"; }; capture " + shellPath(name)
		out, err := exec.Command("sh", "-c", script).Output()
		if err != nil || strings.TrimPrefix(string(out), "./") != name || strings.HasPrefix(string(out), "-") {
			t.Fatalf("argument %q: got %q, error %v", name, out, err)
		}
	}
}

func TestReportDiagnosticVisibility(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	for _, mode := range []struct {
		name    string
		level   log.Level
		visible int
	}{
		{"default", log.InfoLevel, 3},
		{"quiet", log.WarnLevel, 2},
		{"very quiet", log.ErrorLevel, 1},
		{"verbose", log.DebugLevel, 4},
	} {
		t.Run(mode.name, func(t *testing.T) {
			log.SetLevel(mode.level)
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			stderr := os.Stderr
			defer func() {
				os.Stderr = stderr
				refreshReportColors()
			}()
			os.Stderr = w
			labels := []string{"ERROR", "WARNING", "INFO", "DEBUG"}
			for i, level := range []log.Level{log.ErrorLevel, log.WarnLevel, log.InfoLevel, log.DebugLevel} {
				ReportDiagnostic("section-"+labels[i], level, "[fr.po]", "reason", "", "detail")
			}
			ReportDiagnostic("", log.InfoLevel, "[fr.po]", "hint")
			ReportSection("empty", false, log.InfoLevel, "")
			ReportDiagnostic("empty", log.ErrorLevel, "")
			reportFindings("empty", log.ErrorLevel, nil, "orphan")
			for _, level := range []log.Level{log.ErrorLevel, log.WarnLevel, log.InfoLevel} {
				name := level.String()
				ReportSection("legacy-"+name, level != log.ErrorLevel, level, "", "message")
				reportFindings("filtered-"+name, level, []string{"message"}, "advice-"+name)
			}
			w.Close()
			data, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			index := strings.Index(string(data), "❌ legacy-error")
			if index < 0 || strings.Contains(string(data), "empty") || strings.Contains(string(data), "orphan") {
				t.Fatalf("unexpected sections: %q", data)
			}
			out, rest := string(data[:index]), string(data[index:])
			for i, name := range []string{"error", "warning", "info"} {
				if !strings.Contains(rest, "legacy-"+name) ||
					strings.Contains(rest, "filtered-"+name) != (i < mode.visible) ||
					strings.Contains(rest, "advice-"+name) != (i < mode.visible) {
					t.Errorf("unexpected visibility for %s: %q", name, rest)
				}
			}
			lines := 4 * mode.visible
			if mode.visible >= 3 {
				lines++
			}
			if strings.Count(out, "\n") != lines || strings.Contains(out, "hint") != (mode.visible >= 3) {
				t.Fatalf("unexpected report lines: %q", out)
			}
			for i, label := range labels {
				want := 0
				if i < mode.visible {
					want = 4 // title and three labeled lines
				}
				if label == "INFO" && mode.visible >= 3 {
					want++
				}
				if strings.Count(out, label) != want {
					t.Errorf("expected %d occurrences of %s in %q", want, label, out)
				}
			}
		})
	}
}
