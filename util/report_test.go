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
			w.Close()
			data, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			out := string(data)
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
