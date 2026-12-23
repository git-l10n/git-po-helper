package util

import (
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestGitDeclarations(t *testing.T) {
	const head = "msgid \"\"\nmsgstr \"\"\n"
	const git = head + `"Project-Id-Version: Git Russian Localization Project\n"` + "\n"
	for _, tc := range []struct {
		data, rule string
	}{
		{"", "header.structure"},
		{head + head, "header.structure"},
		{head, "header.project"},
		{head + `"Project-Id-Version: Gitk"`, "header.project"},
		{head + `"Project-Id-Version: \t"`, "header.project"},
		{git + `"PROJECT-ID-VERSION: Git"`, "header.duplicate"},
		{git, ""},
		{head + `"Project-Id-Version : Git"`, "header.project"},
		{git + `"Project-Id-Version : Git"`, ""},
		{head + `"PROJECT-id-VERSION:  \tGit"`, ""},
		{head + `"Project-Id-Version: \107it v2.53"`, ""},
	} {
		entries, err := decodePoCatalog("", "", []byte(tc.data))
		if err != nil {
			t.Fatal(err)
		}
		declared := decodedProject(entries)
		if genericProject.effectiveProject(declared) != declared {
			t.Fatal("generic project overridden")
		}
		for _, policy := range []projectPolicy{localGitProject, trustedGitProject} {
			if policy.effectiveProject(declared) != "Git" {
				t.Fatal("Git policy overridden")
			}
		}
		for _, pot := range []bool{false, true} {
			if _, issues := genericProject.declarations(entries, pot); len(issues) != 0 {
				t.Errorf("generic: %+v", issues)
			}
			h, issues := localGitProject.declarations(entries, pot)
			if (h == nil) != (tc.rule == "header.structure") ||
				tc.rule == "" && len(issues) != 0 ||
				tc.rule != "" && (len(issues) != 1 || issues[0].rule != tc.rule ||
					issues[0].level != log.ErrorLevel || issues[0].status() != 1) {
				t.Errorf("%q POT=%t: %+v", tc.data, pot, issues)
			}
		}
	}
	for _, key := range []string{"Language", "Content-Type", "Content-Transfer-Encoding", "Plural-Forms"} {
		line := `"` + key + `: value\n"` + "\n"
		for n, data := range []string{git + line, git + line + strings.ToLower(line) + line} {
			entries, err := decodePoCatalog("", "", []byte(data))
			_, generic := genericProject.declarations(entries, false)
			_, issues := trustedGitProject.declarations(entries, false)
			_, pot := checkGitDeclarations(entries, true)
			if err != nil || len(generic) != 0 || len(pot) != 0 || len(issues) != n || n > 0 &&
				(issues[0].message != "duplicate "+key+" at lines 4, 5 and 6" ||
					issues[0].level != log.ErrorLevel || issues[0].status() != 1) {
				t.Errorf("%s: %+v, %+v, %v", key, issues, pot, err)
			}
		}
	}
	entries, err := decodePoCatalog("", "", []byte(head+`"Project-Id-Version: Git\q"`))
	if h, issues := checkGitDeclarations(entries, false); err == nil || h != nil || len(issues) != 0 {
		t.Fatalf("bad escape: %+v, %v", issues, err)
	}
}

func TestIndependentDuplicateDeclarations(t *testing.T) {
	entries, err := decodePoCatalog("", "", []byte(`msgid ""
msgstr ""
"Project-Id-Version: Git\nProject-Id-Version: Git\n"
"Language: fr\nLanguage: fr\n"`))
	if err != nil {
		t.Fatal(err)
	}
	for pot, want := range map[bool]int{false: 2, true: 1} {
		h, issues := checkGitDeclarations(entries, pot)
		if h == nil || len(issues) != want || issues[0].rule != "header.duplicate" ||
			issues[0].field != "Project-Id-Version" ||
			!pot && (issues[1].rule != "header.duplicate" || issues[1].field != "Language") {
			t.Errorf("POT=%t: header=%v, issues=%+v", pot, h, issues)
		}
	}
}

func TestGitDeclarationsFieldNames(t *testing.T) {
	const valid = `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Language: fr\n"
"Content-Type: text/plain; charset = UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"
`
	for _, tc := range []struct{ key, rule string }{
		{"Project-Id-Version", "header.project"},
		{"Language", "header.language"},
		{"Content-Type", "header.mime"},
		{"Content-Transfer-Encoding", "header.transfer"},
	} {
		for _, name := range []string{" " + tc.key, tc.key + " ", tc.key + `\t`} {
			data := strings.Replace(valid, tc.key, name, 1)
			entries, err := decodePoCatalog("", "", []byte(data))
			if err != nil {
				t.Fatal(err)
			}
			h, issues := checkGitDeclarations(entries, false)
			_, locale := checkGitLocale("fr.po", h)
			issues = append(issues, locale...)
			issues = append(issues, checkGitMIME(h)...)
			if len(issues) != 1 || issues[0].rule != tc.rule || issues[0].field != tc.key ||
				issues[0].status() != CheckFailed || !strings.HasPrefix(issues[0].message, "missing ") {
				t.Errorf("%q: %+v", name, issues)
			}
		}
	}
}
