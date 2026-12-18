package util

import (
	"io"
	"os"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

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
