package util

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/spf13/viper"
)

func TestGitProjectHeader(t *testing.T) {
	const prefix = "msgid \"\"\nmsgstr \"\"\n"
	const valid = prefix + "\"Project-Id-Version: Git\\n\"\n"
	for _, id := range []string{`msgid "" ""`, "msgid \"\"\n\"\" \"\""} {
		data := strings.Replace(valid, `msgid ""`, id, 1)
		if err := validateGitProject([]byte(data)); err != nil {
			t.Errorf("%q: %v", data, err)
		}
	}
	for _, data := range []string{valid, prefix + `"PROJECT-ID-"
"VERSION: gIt\tTurkish Localization Project\n"`, prefix + `"Project-Id-Version: \107it v2.53: test\n"`, valid + "#~ msgid \"\"\n#~ msgstr \"\"\n"} {
		if err := validateGitProject([]byte(data)); err != nil {
			t.Errorf("%q: %v", data, err)
		}
	}
	for _, data := range []string{"", prefix, valid + valid, "msgctxt \"\"\n" + valid, prefix + `"Project-Id-Version: Gitk\n"`, prefix + `"Project-Id-Version:   \n"`, prefix + `"Project-Id-Version: Other\n"`} {
		if validateGitProject([]byte(data)) == nil {
			t.Errorf("accepted %q", data)
		}
	}
	if err := validateGitProject([]byte(valid + `"project-id-version: Git\n"`)); err == nil || !strings.Contains(err.Error(), "lines 3 and 4") {
		t.Errorf("duplicate: %v", err)
	}
}

func TestCommitSession(t *testing.T) {
	for _, event := range []string{"", "push", "workflow"} {
		s, err := new(CheckInvocation).commitSession(event, "build")
		if err != nil || s.git != nil {
			t.Fatalf("unexpected Git policy for %s", event)
		}
	}
	for _, event := range []string{"pull_request", "pull_request_target"} {
		for _, option := range []string{"build", "make", "update", "use_if_exist"} {
			if _, err := new(CheckInvocation).commitSession(event, option); err == nil {
				t.Errorf("accepted %s", option)
			}
		}
		for option, want := range map[string]DefaultPotAction{"": DefaultPotActionDownload, "auto": DefaultPotActionDownload, "download": DefaultPotActionDownload, "false": DefaultPotActionNo, "no": DefaultPotActionNo, "local.pot": DefaultPotActionUseIfExist} {
			s, err := new(CheckInvocation).commitSession(event, option)
			if err != nil {
				t.Fatal(err)
			}
			cfg := s.project("Other", "po/fr.po")
			if cfg.ProjectName != "Git" || cfg.MinGettextVersion != "0.14" || cfg.GetEffectiveAction() != want || cfg.DownloadURL != PotFileURL {
				t.Errorf("%q: %+v", option, cfg)
			}
		}
	}
}

func TestFormatInvocation(t *testing.T) {
	inv := &CheckInvocation{NoGoFormatCheck: true}
	var sessions []*checkSession
	for _, event := range []string{"push", "pull_request"} {
		s, err := inv.commitSession(event, "no")
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, s)
	}
	offline, err := inv.gitSession("local.pot", true)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var warnings atomic.Int32
	for _, s := range append(sessions, offline) {
		if s.invocation != inv || !s.invocation.NoGoFormatCheck {
			t.Fatal("session lost invocation")
		}
		wg.Go(func() { s.invocation.OverrideWarning.Do(func() { warnings.Add(1) }) })
	}
	wg.Wait()
	if warnings.Load() != 1 {
		t.Fatal("expected one warning per invocation")
	}
	sessions[1].git.MinGettextVersion = "0.15"
	if sessions[0].git != nil || offline.git.MinGettextVersion != "0.14" {
		t.Fatal("project config leaked between sessions")
	}
}

func TestGitMinimum(t *testing.T) {
	const body = "msgctxt \"context\"\nmsgid \"A\"\nmsgstr \"a\"\n"
	preparePoFilterTestRepo(t, potCheckPOHeader(body))
	home := t.TempDir()
	t.Setenv("HOME", home)
	defer viper.Set("config", viper.Get("config"))
	defer viper.Set("check--no-check-filter", viper.Get("check--no-check-filter"))
	viper.Set("check--no-check-filter", true)
	viper.Set("config", "")
	writeReviewCheckFile(t, "git.pot", potCheckPOHeader(body))
	writeReviewCheckFile(t, "po/fr.po", gitCatalogFixture("fr.po", body))
	configure := func(path, version string) {
		writeReviewCheckFile(t, path, `projects:
  Other: {min_gettext_version: "1.1"}
  gIT:
    download_url: http://invalid/
    default_action: build
    build_cmd: [untrusted]
    min_gettext_version: "`+version+`"
`)
	}
	check := func(want, origin string) {
		t.Helper()
		got, source, err := gitMinimum("0.14")
		if err != nil || got != want || source != origin {
			t.Fatalf("want %s (%s), got %s (%s), %v", want, origin, got, source, err)
		}
	}
	check("0.14", "built-in")
	configure(filepath.Join(home, ".git-po-helper.yaml"), "0.16")
	check("0.16", "home")
	configure(".git-po-helper.yaml", "")
	check("0.16", "home")
	configure(".git-po-helper.yaml", "0.15")
	check("0.15", "repository")
	for _, disabled := range []bool{true, false} {
		inv := &CheckInvocation{NoGoFormatCheck: disabled}
		s, err := inv.commitSession("pull_request", "")
		if err != nil {
			t.Fatal(err)
		}
		want, result := "0.15", CheckPassed
		if disabled {
			want, result = "0.14", CheckFailed
		}
		cfg := s.project("Other", "po/sub/fr.po")
		if cfg.MinGettextVersion != want || cfg.DownloadURL != PotFileURL || !cfg.trustedDownload ||
			cfg.GetEffectiveAction() != DefaultPotActionDownload || cfg.BuildCmd[0] != "make" {
			t.Fatalf("disabled=%v: %+v", disabled, cfg)
		}
		if got := inv.CheckPo("git-l10n", "git.pot", "po/fr.po"); got != result {
			t.Fatalf("disabled=%v: got %v, want %v", disabled, got, result)
		}
	}
	if err := os.Remove(".git-po-helper.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".git-po-helper.yaml"), ".git-po-helper.yaml"); err != nil {
		t.Fatal(err)
	}
	if _, err := new(CheckInvocation).commitSession("pull_request", ""); err == nil {
		t.Fatal("accepted repository configuration symlink")
	}
	viper.Set("config", "trusted.yaml")
	configure("trusted.yaml", "0.24")
	check("0.24", "--config")
	configure("trusted.yaml", "")
	check("0.14", "built-in")
	configure("trusted.yaml", "secret")
	if _, err := new(CheckInvocation).gitSession("no", false); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unexpected invalid version diagnostic: %v", err)
	}
	viper.Set("config", "")
	if _, err := (&CheckInvocation{NoGoFormatCheck: true}).gitSession("no", false); err != nil {
		t.Fatal(err)
	}
}
