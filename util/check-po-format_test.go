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
	a.findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: "fr.po", FirstLine: 9, Rule: "format.argument-mismatch", Family: "c", Expected: "%s", Actual: "%d", Reason: "type", HasForm: true, Form: 2, Argument: 1},
		Level: log.ErrorLevel, Sources: []string{"native"}, TargetGroups: []string{"0.26"}, NativeDetails: []string{"original diagnostic"}})
	output := adviceOutput(t, func() { a.report("[fr.po]") })
	for _, s := range []string{"Syntax check with msgfmt", "found 1 fatal error", "[fr.po:9]", "Rule: format.argument-mismatch", "msgstr[2] argument 1", "Sources: msgfmt", "0.26", "original diagnostic"} {
		if strings.Count(output, s) != 1 {
			t.Errorf("expected %q once in %s", s, output)
		}
	}
}

func TestInheritedFormats(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	// Count individual msgfmt runs, including successful inherited files.
	log.SetLevel(log.DebugLevel)
	for _, key := range []string{"pot-file", "github-action-event", "check--no-check-filter"} {
		defer viper.Set(key, viper.Get(key))
	}
	viper.Set("check--no-check-filter", true)
	body := "msgid \"A\"\nmsgstr \"a\"\n"
	preparePoFilterTestRepo(t, potCheckPOHeader(body))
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
		if err := os.WriteFile(path, []byte(gitCatalogFixture(path, body)), 0600); err != nil {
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
					output := adviceOutput(t, func() { got = inv.CheckCommitsWithPolicy(policy, tc.revisions, nil, option) })
					ok := got == CheckPassed && len(calls) == 0
					if !off {
						ok = got == CheckFailed && len(calls) == 3 &&
							calls[catalogRevision{first, "po/fr.po"}] == 1 &&
							calls[catalogRevision{head, "po/fr.po"}] == 1 &&
							calls[catalogRevision{head, "po/de.po"}] == 1 &&
							strings.Count(output, "format.inherited") == 1
					}
					wantNative := 3
					// Git header checks also assess inherited translations with
					// msgfmt when Go format simulation is disabled.
					if off && policy == "generic" {
						wantNative = tc.nativeOff
					}
					if !ok || strings.Count(output, "Syntax check with msgfmt") != wantNative {
						t.Fatalf("%s %+v %s off=%v got %v calls %v\n%s", policy, tc, option, off, got, calls, output)
					}
				}
			}
		}
	}

	t.Run("nested", func(t *testing.T) {
		viper.Set("github-action-event", "pull_request")
		viper.Set("pot-file", pot)
		cfg := findProjectByName(getMergedProjectPotConfigs(), "Git")
		defer func(old string) { cfg.MinGettextVersion = old }(cfg.MinGettextVersion)
		cfg.MinGettextVersion = "1.1"

		const path = "po/sub/example.po"
		if err := os.Mkdir("po/sub", 0700); err != nil {
			t.Fatal(err)
		}
		body = strings.Replace(body, `msgid "A"`, `msgid "outside template"`, 1)
		write(path)
		git("add", path)
		tip := git("commit-tree", git("write-tree"), "-p", head, "-m", `l10n: Example

Signed-off-by: Test Writer <t@t.com>`)
		if err := os.WriteFile(".git-po-helper.yaml", []byte(`projects: {Git: {min_gettext_version: "1.1"}}`), 0600); err != nil {
			t.Fatal(err)
		}
		check := func(policy string, off bool) {
			t.Helper()
			var nested, top int
			rule := func(locale string, c *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
				e := entries[0]
				if !c.GenericOnly() {
					t.Fatal("expected gettext 1.1 coverage")
				}
				if e.Path != path {
					top++
					return
				}
				nested++
				if locale != "example" || e.Revision != tip {
					t.Fatal(locale, e.Revision)
				}
				out.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: e.Path, FirstLine: e.FirstLine, Rule: "format.nested"}, Level: log.ErrorLevel})
			}
			inv := &CheckInvocation{NoGoFormatCheck: off, formatRules: []poFormatRule{rule}}
			var got CheckResult
			output := adviceOutput(t, func() { got = inv.CheckCommitsWithPolicy(policy, []string{"HEAD.." + tip}, nil, pot) })
			warnings := strings.Count(output, "is unverified")
			ok := got == CheckPassed && nested == 0 && top == 0 && warnings == 0
			if !off {
				ok = got == CheckFailed && nested == 1 && top > 0 && warnings == 1 && strings.Count(output, "format.nested") == 1
			}
			if !ok || !strings.Contains(output, path+"@") {
				t.Fatalf("off=%v got %v nested=%d top=%d\n%s", off, got, nested, top, output)
			}
		}
		for _, policy := range []string{"generic", "auto"} {
			check(policy, true)
			check(policy, false)
			check(policy, false) // A fresh invocation must warn again.
		}
	})
}

func TestPendingFormats(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.DebugLevel)
	key := catalogRevision{"abcdef123456", "po/fr.po"}
	f := FormatFinding{FormatFindingKey: FormatFindingKey{Path: key.path, Revision: key.revision,
		Phase: "translation", Rule: "format.argument-mismatch", Argument: 1, Family: "c", Reason: "type"},
		Level: log.ErrorLevel, Sources: []string{"history/go", "native"}, NativeDetails: []string{"native detail"}}
	var a poAssessment
	a.findings.Add(f)
	a.findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Rule: "format.newline"}, Level: log.ErrorLevel})
	for _, tc := range []struct {
		option, head string
		off, delay   bool
	}{
		{"no", key.revision, false, false},
		{"local.pot", key.revision, true, false},
		{"local.pot", "other", false, false},
		{"local.pot", key.revision, false, true},
	} {
		s, err := (&CheckInvocation{NoGoFormatCheck: tc.off}).commitSession("pull_request", tc.option)
		if err != nil {
			t.Fatal(err)
		}
		s.beginFormats(tc.head)
		out := adviceOutput(t, func() { s.reportFormats(key, "[fr.po]", a) })
		if strings.Contains(out, f.Rule) == tc.delay || !strings.Contains(out, "format.newline") {
			t.Fatalf("%+v: %s", tc, out)
		}
		if !tc.delay {
			continue
		}
		extra := f
		extra.Sources = []string{"final/template"}
		extra.NativeDetails = nil
		out = adviceOutput(t, func() {
			if s.finishFormats(key, "", FormatFindings{items: []FormatFinding{extra}}) != CheckFailed {
				t.Error("missing template failure")
			}
			s.drainFormats()
		})
		for _, part := range []string{f.Rule, "history/go", "native detail", "final/template"} {
			if strings.Count(out, part) != 1 {
				t.Fatalf("%s: %s", part, out)
			}
		}
	}
}

func TestDrainFormatsOnFailure(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	inv := new(CheckInvocation)
	key := catalogRevision{"abcdef123456", "po/fr.po"}
	const entry = "msgid \"one\"\nmsgstr \"un\"\n"
	data := []byte(gitCatalogFixture(key.path, entry))
	path := filepath.Join(t.TempDir(), "retry.pot")
	for _, stage := range []string{"early", "missing", "retry"} {
		s, err := inv.commitSession("pull_request", path)
		if err != nil {
			t.Fatal(err)
		}
		out := adviceOutput(t, func() {
			s.beginFormats(key.revision)
			defer s.drainFormats()
			s.checked = map[catalogRevision]catalogStatus{key: {syntax: CheckPassed, result: CheckPassed}}
			if stage == "retry" {
				if err := os.WriteFile(path, []byte(potCheckPOHeader(entry)), 0600); err != nil {
					t.Fatal(err)
				}
				if got := s.compareGitCatalog(key.revision, key.path, data); got != CheckPassed {
					t.Fatalf("retry got %v", got)
				}
				return
			}
			var a poAssessment
			a.findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: key.path, Revision: key.revision,
				Phase: "translation", Rule: "format.argument-mismatch"}, Level: log.ErrorLevel})
			s.reportFormats(key, "[fr.po]", a)
			if stage == "early" {
				return
			}
			s.checked[key] = catalogStatus{syntax: CheckPassed, result: CheckFailed}
			if got := s.compareGitCatalog(key.revision, key.path, data); got != CheckError {
				t.Fatalf("got %v", got)
			}
		})
		want := 1
		if stage == "retry" {
			want = 0
		}
		if strings.Count(out, "format.argument-mismatch") != want || stage == "missing" && !strings.Contains(out, "retry.pot") || s.pending != nil {
			t.Fatalf("%s: %s", stage, out)
		}
	}
}

func TestFinalTrustedFormats(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.DebugLevel)
	const head = "abcdef123456"
	const flag = "#, c-format\n"
	const id = "msgid \"file %s\"\n"
	const bad = id + "msgstr \"fichier %d\"\n"
	path := filepath.Join(t.TempDir(), "git.pot")
	if err := os.WriteFile(path, []byte(flag+id+"msgstr \"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, data       string
		off, inherited   bool
		want             CheckResult
		flags, arguments int
	}{
		{"disabled", bad, true, true, CheckPassed, 0, 0},
		{"recovery", id + "msgstr \"\\q\"\n", false, false, CheckError, 0, 0},
		{"inherited", bad, false, true, CheckFailed, 1, 1},
		{"checked", bad, false, false, CheckFailed, 1, 1},
		{"missing", id + "msgstr \"fichier %s\"\n", false, false, CheckFailed, 1, 0},
		{"merged", flag + bad, false, false, CheckFailed, 0, 1},
		{"conflict", flag + "#, no-c-format\n" + id + "msgstr \"fichier %s\"\n", false, false, CheckFailed, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			inv := &CheckInvocation{NoGoFormatCheck: tc.off, formatRules: []poFormatRule{
				func(string, *FormatCoverage, []decodedPoEntry, *FormatFindings) { calls++ },
			}}
			s, err := inv.commitSession("pull_request", path)
			if err != nil {
				t.Fatal(err)
			}
			key := catalogRevision{head, "po/fr.po"}
			data := []byte(gitCatalogFixture(key.path, tc.data))
			if tc.name == "recovery" {
				dir := t.TempDir()
				t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
				script := `#!/bin/sh
/bin/cat >/dev/null
/bin/mkdir "$0.ran" || exit 7
printf '%s' '` + gitCatalogFixture(key.path, bad) + `'`
				if err := os.WriteFile(filepath.Join(dir, "msgcat"), []byte(script), 0755); err != nil {
					t.Fatal(err)
				}
			}
			s.beginFormats(head)
			const message = "fr.po:10: format specifications in 'msgid' and 'msgstr' for argument 1 are not the same"
			out := adviceOutput(t, func() {
				defer s.drainFormats()
				if !tc.inherited {
					native := msgfmtResult{status: CheckPassed}
					if tc.name == "merged" {
						native = msgfmtResult{input: "fr.po", status: CheckFailed, lines: []msgfmtLine{{msgfmtDiagnostic, message}}}
					}
					a := s.assessFormats(native, &FileRevision{File: key.path, Revision: head}, "fr", data)
					if tc.name == "recovery" && a.status != CheckPassed {
						t.Fatalf("first recovery failed: %v", a.extractionErr)
					}
					s.reportFormats(key, "[fr.po]", a)
					s.checked = map[catalogRevision]catalogStatus{key: {syntax: native.status, result: a.status}}
				}
				if got := s.compareGitCatalog(head, key.path, data); got != tc.want {
					t.Errorf("got %v want %v", got, tc.want)
				}
			})
			if tc.name == "recovery" && strings.Count(out, "exit status 7") != 1 {
				t.Error(out)
			}
			if strings.Count(out, "format.flags") != tc.flags || strings.Count(out, "format.argument-mismatch") != tc.arguments || !tc.off && calls != 1 {
				t.Errorf("%d generic checks: %s", calls, out)
			}
			if tc.name == "merged" {
				for _, source := range []string{"Sources: Go, msgfmt, POT", message} {
					if strings.Count(out, source) != 1 {
						t.Errorf("expected %q once in %s", source, out)
					}
				}
			}
		})
	}
}

func TestFinalFormatIsolation(t *testing.T) {
	const head = "abcdef123456"
	const entry = "msgid \"file %s\"\nmsgstr \"file %s\"\n"
	const flag = "#, c-format\n"
	path := filepath.Join(t.TempDir(), "git.pot")
	if err := os.WriteFile(path, []byte(flag+entry), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := new(CheckInvocation).commitSession("pull_request", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file, flags string
		want        CheckResult
	}{
		{"po/fr.po", "", CheckFailed},
		{"po/de.po", flag, CheckPassed},
	} {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()
			// Independent histories share the same lazy read-only snapshot.
			session := *s
			session.beginFormats(head)
			defer session.drainFormats()
			history := &FileRevision{Revision: "123456abcdef", File: tc.file}
			locale := strings.TrimSuffix(filepath.Base(tc.file), ".po")
			a := session.assessFormats(msgfmtResult{status: CheckPassed}, history, locale, []byte(gitCatalogFixture(tc.file, entry)))
			session.reportFormats(catalogRevision{history.Revision, history.File}, "[old]", a)
			if a.status != CheckPassed || len(session.pending.files) != 0 {
				t.Fatal("template applied or diagnostics deferred for an earlier revision")
			}
			data := []byte(gitCatalogFixture(tc.file, tc.flags+entry))
			if got := session.compareGitCatalog(head, tc.file, data); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFinalFormatSwitches(t *testing.T) {
	const head = "abcdef123456"
	const entry = "msgid \"file %s\"\nmsgstr \"file %s\"\n"
	const other = "msgid \"other\"\nmsgstr \"autre\"\n"
	snap, err := parseSnapshot([]byte("#, c-format\n"+entry+other), "git.pot")
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{"no", "download"} {
		s, err := (&CheckInvocation{NoGoFormatCheck: option == "download"}).commitSession("pull_request", option)
		if err != nil {
			t.Fatal(err)
		}
		s.snapshot = func() (*templateSnapshot, error) {
			if option == "no" {
				t.Fatal("disabled comparison requested a snapshot")
			}
			return snap, nil
		}
		s.beginFormats(head)
		for _, input := range []string{entry, other + entry} {
			want := CheckPassed
			if option == "download" {
				// Missing and out-of-order entries still fail without Go formats.
				want = CheckFailed
			}
			if got := s.compareGitCatalog(head, "po/fr.po", []byte(gitCatalogFixture("fr.po", input))); got != want {
				t.Errorf("%s: got %v, want %v", option, got, want)
			}
		}
	}
}

func TestStandaloneFeatures(t *testing.T) {
	const body = "msgid \"a\"\nmsgstr \"b\"\n"
	const obsolete = "#~| msgid \"old\"\n#~ msgid \"a\"\n#~ msgstr \"b\"\n"
	for _, tc := range []struct{ input, minimum, reason string }{
		{"msgctxt \"\"\n" + body, "0.14", "msgctxt"},
		{"msgctxt \"\"\n" + body, "0.15", ""},
		{"#| msgctxt \"old\"\n" + body, "0.14", "previous msgctxt"},
		{obsolete, "0.15", "obsolete previous"},
		{obsolete, "0.16", ""},
	} {
		s := checkSession{invocation: new(CheckInvocation), git: &ProjectPotConfig{MinGettextVersion: tc.minimum}}
		a := s.assessFormats(msgfmtResult{status: CheckPassed}, &FileRevision{File: "po/sub/fr.po"}, "fr", []byte(potCheckPOHeader(tc.input)))
		got := a.findings.Ordered()
		if tc.reason == "" {
			if a.status != CheckPassed || len(got) != 0 {
				t.Errorf("%+v: %+v", tc, a)
			}
		} else if a.status != CheckFailed || len(got) != 1 || !strings.HasPrefix(got[0].Reason, tc.reason) {
			t.Errorf("%+v: %+v", tc, a)
		}
	}
}
