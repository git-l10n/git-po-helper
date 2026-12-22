package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func TestPoFormatBatch(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	for _, key := range []string{"pot-file", "check--no-check-filter"} {
		defer viper.Set(key, viper.Get(key))
	}
	viper.Set("pot-file", "no")
	viper.Set("check--no-check-filter", true)
	dir := t.TempDir()
	configs := getMergedProjectPotConfigs()
	defer func() { cachedMergedProjectPotConfigs = configs }()
	for locale, minimum := range map[string]string{"de": "0.24", "es": "1.1", "fr": "0.24"} {
		project := "project-" + locale
		cachedMergedProjectPotConfigs = append(cachedMergedProjectPotConfigs, &ProjectPotConfig{ProjectName: project, MinGettextVersion: minimum})
		data := strings.Replace(potCheckPOHeader("msgid \"A\"\nmsgstr \"a\"\n"), "Git", project, 1)
		if err := os.WriteFile(filepath.Join(dir, locale+".po"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		level             log.Level
		disabled, invalid bool
		want              CheckResult
		calls, warnings   int
	}{
		{log.DebugLevel, false, false, CheckFailed, 3, 1},
		{log.ErrorLevel, false, false, CheckFailed, 3, 0},
		{log.DebugLevel, true, false, CheckPassed, 0, 0},
		{log.DebugLevel, false, true, CheckError, 2, 1},
	} {
		log.SetLevel(tc.level)
		if tc.invalid {
			findProjectByName(cachedMergedProjectPotConfigs, "project-es").MinGettextVersion = "bad"
		}
		var calls int
		rule := func(locale string, c *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
			calls++
			if len(entries) != 2 || c.GenericOnly() != (locale == "es") || !c.GenericOnly() && c.groups[0].Versions[0] != "0.26" {
				t.Fatalf("wrong input or coverage for %s", locale)
			}
			e := entries[1]
			out.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: e.Path, FirstLine: e.FirstLine, Rule: "format.test", Reason: "probe"}, Level: log.ErrorLevel})
		}
		inv := &CheckInvocation{NoGoFormatCheck: tc.disabled, formatRules: []poFormatRule{rule}}
		var got CheckResult
		output := adviceOutput(t, func() { got = inv.CheckPo("generic", "", dir) })
		if got != tc.want || calls != tc.calls || strings.Count(output, "is unverified") != tc.warnings || strings.Count(output, "format.test") != tc.calls {
			t.Fatalf("%+v: got %v, calls %d\n%s", tc, got, calls, output)
		}
	}
}

func TestPoFormatReport(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.DebugLevel)
	a := poAssessment{native: msgfmtResult{status: CheckFailed, lines: []msgfmtLine{{text: "found 1 fatal error"}}}}
	a.findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: "fr.po", FirstLine: 9, Rule: "format.test", Reason: "type", HasForm: true, Form: 2, Argument: 1},
		Level: log.ErrorLevel, Sources: []string{"native"}, TargetGroups: []string{"0.26"}, NativeDetails: []string{"original diagnostic"}})
	output := adviceOutput(t, func() { a.report("[fr.po]") })
	for _, s := range []string{"Syntax check with msgfmt", "found 1 fatal error", "fr.po:9: format.test", "msgstr[2] argument 1", "native", "0.26", "original diagnostic"} {
		if strings.Count(output, s) != 1 {
			t.Errorf("expected %q once in %s", s, output)
		}
	}
}
