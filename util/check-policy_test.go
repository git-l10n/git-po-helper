package util

import (
	"strings"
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
		s, err := commitSession(event, "build")
		if err != nil || s.git != nil {
			t.Fatalf("unexpected Git policy for %s", event)
		}
	}
	for _, event := range []string{"pull_request", "pull_request_target"} {
		for _, option := range []string{"build", "make", "update", "use_if_exist"} {
			if _, err := commitSession(event, option); err == nil {
				t.Errorf("accepted %s", option)
			}
		}
		for option, want := range map[string]DefaultPotAction{"": DefaultPotActionDownload, "auto": DefaultPotActionDownload, "download": DefaultPotActionDownload, "false": DefaultPotActionNo, "no": DefaultPotActionNo, "local.pot": DefaultPotActionUseIfExist} {
			s, err := commitSession(event, option)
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
