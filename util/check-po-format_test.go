package util

import (
	"os"
	"os/exec"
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

func TestInheritedFormats(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	for _, key := range []string{"pot-file", "github-action-event", "check-commits--policy", "check--no-check-filter"} {
		defer viper.Set(key, viper.Get(key))
	}
	viper.Set("check--no-check-filter", true)
	body := potCheckPOHeader("msgid \"A\"\nmsgstr \"a\"\n")
	preparePoFilterTestRepo(t, body)
	t.Setenv("GIT_AUTHOR_NAME", "Test Writer")
	t.Setenv("GIT_COMMITTER_NAME", "Test Writer")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t.com")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t.com")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = gitTestEnv()
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(args, err)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pot := filepath.Join(t.TempDir(), "git.pot")
	write(pot)
	write("po/fr.po")
	git("add", "po/fr.po")
	first := git("commit-tree", git("write-tree"), "-p", "HEAD", "-m", "l10n: French\n\nSigned-off-by: Test Writer <t@t.com>")
	write("po/de.po")
	git("add", "po/de.po")
	head := git("commit-tree", git("write-tree"), "-p", "HEAD", "-p", first, "-m", "Merge translations\n\nSigned-off-by: Test Writer <t@t.com>")
	for _, policy := range []string{"generic", "auto"} {
		viper.Set("check-commits--policy", policy)
		history := []string{head, "^HEAD"}
		for _, tc := range []struct {
			event     string
			revisions []string
			nativeOff int
		}{
			{"push", history, 2},
			{"pull_request", history, 2},
			{"pull_request", []string{"HEAD.." + head}, 3}, // checkFinal also checks inherited fr.po.
		} {
			viper.Set("github-action-event", tc.event)
			for _, option := range []string{"no", pot} {
				viper.Set("pot-file", option)
				for _, off := range []bool{false, true} {
					calls := map[catalogRevision]int{}
					rule := func(locale string, _ *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
						e := entries[0]
						calls[catalogRevision{e.Revision, e.Path}]++
						if e.Revision == head && locale == "fr" {
							out.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: e.Path, FirstLine: e.FirstLine, Rule: "format.inherited"}, Level: log.ErrorLevel})
						}
					}
					inv := &CheckInvocation{NoGoFormatCheck: off, formatRules: []poFormatRule{rule}}
					var got CheckResult
					output := adviceOutput(t, func() { got = inv.CheckCommits(tc.revisions, nil, option) })
					ok := got == CheckPassed && len(calls) == 0
					if !off {
						ok = got == CheckFailed && len(calls) == 3 &&
							calls[catalogRevision{first, "po/fr.po"}] == 1 &&
							calls[catalogRevision{head, "po/fr.po"}] == 1 &&
							calls[catalogRevision{head, "po/de.po"}] == 1 &&
							strings.Count(output, "format.inherited") == 1
					}
					wantNative := 3
					if off {
						wantNative = tc.nativeOff
					}
					if !ok || strings.Count(output, "Syntax check with msgfmt") != wantNative {
						t.Fatalf("%s %+v %s off=%v got %v calls %v\n%s", policy, tc, option, off, got, calls, output)
					}
				}
			}
		}
	}
}
