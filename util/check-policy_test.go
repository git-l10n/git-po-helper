package util

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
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
