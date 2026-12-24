package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/util/utiltest"
	"github.com/spf13/viper"
)

func TestCheckPoMetaNewlines(t *testing.T) {
	tests := []struct {
		name     string
		metaStr  string // header msgstr in PO format (escaped)
		wantErr  bool
		wantMsgs int
	}{
		{
			name:     "normal meta",
			metaStr:  "Project-Id-Version: git\nContent-Type: text/plain; charset=UTF-8\n",
			wantErr:  false,
			wantMsgs: 0,
		},
		{
			name:     "literal backslash-n in meta line",
			metaStr:  "Project-Id-Version: foo\\\\nbar\nContent-Type: text/plain\n",
			wantErr:  true,
			wantMsgs: 1,
		},
		{
			name:     "multiple lines with literal backslash-n",
			metaStr:  "Key1: value1\nKey2: value\\\\nbroken\nKey3: value3\n",
			wantErr:  true,
			wantMsgs: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := &GettextPO{
				HeaderEntry: GettextEntry{
					MsgStr: []string{tt.metaStr},
				},
				Entries: []GettextEntry{},
			}
			errs := checkPoMetaEscapeChars(po, nil)
			if (len(errs) != 0) != tt.wantErr {
				t.Errorf("metadata diagnostics = %v, want error %v", errs, tt.wantErr)
			}
			if tt.wantErr && len(errs) < tt.wantMsgs {
				t.Errorf("checkPoMetaNewlines() got %d errs, want at least %d", len(errs), tt.wantMsgs)
			}
			if !tt.wantErr && len(errs) != 0 {
				t.Errorf("checkPoMetaNewlines() got %d errs, want 0: %v", len(errs), errs)
			}
		})
	}
}

func TestCheckPoFileWithPrompt_MetaNewlines(t *testing.T) {
	viper.Set("check-po--no-check-filter", true)
	defer viper.Set("check-po--no-check-filter", nil)
	// Create a temp PO file with literal \n in header meta.
	// In PO file: \\n -> decoded as backslash+n (abnormal).
	tmpDir := t.TempDir()
	poPath := filepath.Join(tmpDir, "zh_CN.po")
	poContent := "msgid \"\"\nmsgstr \"\"\n\"Project-Id-Version: foo\\\\nbar\\n\"\n\"Content-Type: text/plain; charset=UTF-8\\n\"\n\nmsgid \"Hello\"\nmsgstr \"你好\"\n"
	if err := os.WriteFile(poPath, []byte(poContent), 0644); err != nil {
		t.Fatalf("write temp po: %v", err)
	}

	result := CheckPoFileWithPrompt("zh_CN", false, "[zh_CN.po]", &FileRevision{Revision: "", File: poPath})
	if result != CheckFailed {
		t.Error("CheckPoFileWithPrompt expected to fail for meta with literal \\n, got ok")
	}
}

func TestClassifyPoLocations(t *testing.T) {
	tests := []struct {
		name     string
		comments [][]string
		filter   string
		problem  string
	}{
		{"no entries", nil, "gettext-no-location", ""},
		{"absent", [][]string{nil, {"#. extracted"}}, "gettext-no-location", ""},
		{"file only", [][]string{{"#: a.c b.c"}, {"#: c.c"}}, "gettext-no-line-number", ""},
		{"numbered", [][]string{{"#: a.c:42"}, {"#: b.c:116,5"}}, "", "contains line number"},
		{"mixed entries", [][]string{nil, {"#: a.c"}}, "", "mixed location formats"},
		{"mixed reversed", [][]string{{"#: a.c"}, nil}, "", "mixed location formats"},
		{"missing and numbered", [][]string{nil, {"#: a.c:42"}}, "", "mixed location formats"},
		{"mixed references", [][]string{{"#: a.c b.c:50"}}, "", "mixed location formats"},
		{"mixed comment lines", [][]string{{"#: a.c", "#: b.c:50"}}, "", "mixed location formats"},
		{"all three", [][]string{nil, {"#: a.c b.c:50"}}, "", "mixed location formats"},
		{"empty", [][]string{{"#:   "}}, "", "empty location comment"},
		{"isolated filename", [][]string{{"#: \u2068a:42 b.c\u2069"}}, "gettext-no-line-number", ""},
		{"isolated filename with line", [][]string{{"#: \u2068a b.c\u2069:42"}}, "", "contains line number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := &GettextPO{
				HeaderEntry: GettextEntry{Comments: []string{"#: header.c:1"}},
				Entries: []GettextEntry{
					{MsgID: "obsolete", Obsolete: true, Comments: []string{"#: old.c:42"}},
				},
			}
			for _, comments := range tt.comments {
				po.Entries = append(po.Entries, GettextEntry{
					MsgID: "active", Fuzzy: true, Comments: comments, EntryLocation: 12,
				})
			}
			filter, diagnostic := classifyPoLocations(po, "[fr.po@index]")
			if filter != tt.filter || (tt.problem == "" && diagnostic != "") ||
				(tt.problem != "" && (!strings.Contains(diagnostic, tt.problem) || !strings.Contains(diagnostic, "[fr.po@index:12]"))) {
				t.Errorf("classifyPoLocations() = %q, %q, want filter %q and diagnostic %q", filter, diagnostic, tt.filter, tt.problem)
			}
		})
	}
}

func TestCheckPoCompatibility(t *testing.T) {
	menu := "Menu"
	tests := []struct {
		name       string
		minVersion string
		entries    []GettextEntry
		wantErr    bool
		wantMsg    string
	}{
		{
			name:       "no compatibility issues",
			minVersion: "0.16",
			entries:    []GettextEntry{{MsgID: "Hello", MsgStr: []string{"你好"}}},
			wantErr:    false,
		},
		{
			name:       "empty minVersion skips check",
			minVersion: "",
			entries:    []GettextEntry{{MsgID: "File", MsgStr: []string{"文件"}, MsgCtxt: &menu}},
			wantErr:    false,
		},
		{
			name:       "msgctxt not supported below 0.15",
			minVersion: "0.14",
			entries:    []GettextEntry{{MsgID: "File", MsgStr: []string{"文件"}, MsgCtxt: &menu}},
			wantErr:    true,
			wantMsg:    "msgctxt not supported by gettext below 0.15",
		},
		{
			name:       "msgctxt allowed with 0.15",
			minVersion: "0.15",
			entries:    []GettextEntry{{MsgID: "File", MsgStr: []string{"文件"}, MsgCtxt: &menu}},
			wantErr:    false,
		},
		{
			name:       "previous msgctxt (#|) not supported below 0.15",
			minVersion: "0.14",
			entries:    []GettextEntry{{MsgID: "Open", MsgStr: []string{"打开"}, Comments: []string{"#| msgctxt \"old context\"\n", "#| msgid \"Open\"\n"}}},
			wantErr:    true,
			wantMsg:    "previous msgctxt (#|) not supported by gettext below 0.15",
		},
		{
			name:       "#~ msgctxt not supported below 0.15",
			minVersion: "0.14",
			entries:    []GettextEntry{{MsgID: "File", MsgStr: []string{"文件"}, MsgCtxt: &menu, Obsolete: true}},
			wantErr:    true,
			wantMsg:    "#~ msgctxt (obsolete with context) not supported by gettext below 0.15",
		},
		{
			name:       "#~| msgid not supported below 0.16",
			minVersion: "0.15",
			entries:    []GettextEntry{{MsgID: "Old", MsgStr: []string{"旧"}, Obsolete: true, Comments: []string{"#~| msgid \"Previous\"\n"}}},
			wantErr:    true,
			wantMsg:    "#~| msgid (obsolete previous) not supported by gettext below 0.16",
		},
		{
			name:       "#~| msgctxt not supported below 0.16",
			minVersion: "0.15",
			entries:    []GettextEntry{{MsgID: "X", MsgStr: []string{"X"}, Obsolete: true, Comments: []string{"#~| msgctxt \"Menu\"\n"}}},
			wantErr:    true,
			wantMsg:    "#~| msgctxt (obsolete previous) not supported by gettext below 0.16",
		},
		{
			name:       "#~| msgid_plural not supported below 0.16",
			minVersion: "0.15",
			entries:    []GettextEntry{{MsgID: "doc", MsgIDPlural: "docs", MsgStr: []string{"文档", "文档"}, Obsolete: true, Comments: []string{"#~| msgid_plural \"files\"\n"}}},
			wantErr:    true,
			wantMsg:    "#~| msgid_plural (obsolete previous) not supported by gettext below 0.16",
		},
		{
			name:       "all features allowed with 0.16",
			minVersion: "0.16",
			entries: []GettextEntry{
				{MsgID: "File", MsgStr: []string{"文件"}, MsgCtxt: &menu},
				{MsgID: "Old", MsgStr: []string{"旧"}, Obsolete: true, Comments: []string{"#~| msgid \"Previous\"\n"}},
				{MsgID: "X", MsgStr: []string{"X"}, Obsolete: true, Comments: []string{"#~| msgctxt \"Menu\"\n"}},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			po := &GettextPO{
				HeaderEntry: GettextEntry{MsgStr: []string{"Content-Type: text/plain; charset=UTF-8\n"}},
				Entries:     tt.entries,
			}
			errs, ok := checkPoCompatibility(po, tt.minVersion)
			if ok == tt.wantErr {
				t.Errorf("checkPoCompatibility(_, %q) ok = %v, want %v", tt.minVersion, ok, !tt.wantErr)
			}
			if tt.wantErr && tt.wantMsg != "" {
				if len(errs) == 0 || !strings.Contains(errs[0].Message, tt.wantMsg) {
					t.Errorf("checkPoCompatibility() errs = %v, want containing %q", errs, tt.wantMsg)
				}
			}
		})
	}
}

func TestCheckPoFileWithPrompt_Compatibility(t *testing.T) {
	tmpDir := t.TempDir()
	poPath := filepath.Join(tmpDir, "zh_CN.po")
	// PO with msgctxt - should fail when project sets MinGettextVersion (e.g. Git 0.14).
	poContent := `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Content-Type: text/plain; charset=UTF-8\n"

msgctxt "Menu"
msgid "File"
msgstr "文件"
`
	if err := os.WriteFile(poPath, []byte(poContent), 0644); err != nil {
		t.Fatalf("write temp po: %v", err)
	}

	viper.Set("check-po--no-check-filter", true)
	defer viper.Set("check-po--no-check-filter", nil)

	result := CheckPoFileWithPrompt("zh_CN", false, "[zh_CN.po]", &FileRevision{Revision: "", File: poPath})
	if result != CheckFailed {
		t.Error("CheckPoFileWithPrompt expected to fail for msgctxt (Git min 0.14 < 0.15), got ok")
	}
}

func TestGenericGettextMinimum(t *testing.T) {
	for _, key := range []string{"check--no-check-filter", "check--allow-obsolete"} {
		defer viper.Set(key, viper.Get(key))
		viper.Set(key, true)
	}
	configs := getMergedProjectPotConfigs()
	defer func() { cachedMergedProjectPotConfigs = configs }()
	path := filepath.Join(t.TempDir(), "fr.po")
	const context = "msgctxt \"Menu\"\nmsgid \"File\"\nmsgstr \"Fichier\"\n"
	const previous = "#~| msgid \"Old\"\n#~ msgid \"File\"\n#~ msgstr \"Fichier\"\n"
	for _, tc := range []struct {
		minimum, entry    string
		enabled, disabled CheckResult
	}{
		{"unknown", context, CheckFailed, CheckPassed},
		{"", context, CheckFailed, CheckPassed}, // template only
		{"0.14", context, CheckFailed, CheckFailed},
		{"0.15", context, CheckPassed, CheckPassed},
		{"0.15.0", context, CheckPassed, CheckFailed}, // legacy comparison
		{"0.15", previous, CheckFailed, CheckFailed},
		{"0.16", previous, CheckPassed, CheckPassed},
		{"0.16.1", previous, CheckPassed, CheckFailed},
		{"bad", context, CheckError, CheckFailed},
	} {
		cfg := &ProjectPotConfig{ProjectName: "OtherProj", PotFilenameRel: "other.pot", MinGettextVersion: tc.minimum}
		cachedMergedProjectPotConfigs = configs
		if tc.minimum != "unknown" {
			cachedMergedProjectPotConfigs = append(configs, cfg)
		}
		data := strings.Replace(potCheckPOHeader(tc.entry), "Git", "OtherProj", 1)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		for _, disabled := range []bool{true, false, true} {
			s := &checkSession{invocation: &CheckInvocation{NoGoFormatCheck: disabled}}
			want := tc.enabled
			if disabled {
				want = tc.disabled
			}
			got := s.checkPoFileWithPrompt("fr", false, "", &FileRevision{File: path})
			if got != want || cfg.MinGettextVersion != tc.minimum {
				t.Errorf("%+v disabled=%v: got %v, want %v, config %q", tc, disabled, got, want, cfg.MinGettextVersion)
			}
		}
	}
}

func TestCmdCheckPo_pathsUnderGitCeiling(t *testing.T) {
	if _, err := exec.LookPath("msgfmt"); err != nil {
		t.Skip("msgfmt not in PATH")
	}

	cmdUpdateTestMu.Lock()
	defer cmdUpdateTestMu.Unlock()

	root := t.TempDir()
	utiltest.MaterializeCmdUpdateTree(t, root)
	utiltest.SetGitCeilingDirectories(t, root)

	potPath := filepath.Join(root, "po", "git.pot")
	defer func() {
		viper.Set("pot-file", "auto")
		viper.Set("check--report-typos", "")
		viper.Set("check-po--no-check-filter", nil)
	}()
	viper.Set("pot-file", potPath)
	viper.Set("check--report-typos", "none")
	viper.Set("check-po--no-check-filter", true)

	t.Run("from project root with po/zh_CN.po", func(t *testing.T) {
		utiltest.Chdir(t, root)
		if CmdCheckPo("po/zh_CN.po") != CheckPassed {
			t.Fatal("CmdCheckPo(po/zh_CN.po) failed from project root")
		}
	})

	t.Run("from project root with po directory", func(t *testing.T) {
		utiltest.Chdir(t, root)
		if CmdCheckPo("po") != CheckPassed {
			t.Fatal("CmdCheckPo(po) failed from project root")
		}
	})

	t.Run("from po with zh_CN.po", func(t *testing.T) {
		utiltest.Chdir(t, filepath.Join(root, "po"))
		if CmdCheckPo("zh_CN.po") != CheckPassed {
			t.Fatal("CmdCheckPo(zh_CN.po) failed from po/")
		}
	})

	t.Run("from po with current directory", func(t *testing.T) {
		utiltest.Chdir(t, filepath.Join(root, "po"))
		if CmdCheckPo(".") != CheckPassed {
			t.Fatal("CmdCheckPo(.) failed from po/")
		}
	})
}

func TestSinglePoResults(t *testing.T) {
	const skip, locations, typos = "check--no-check-filter", "check--report-file-locations", "check--report-typos"
	for _, key := range []string{skip, locations, typos, "github-action-event"} {
		defer viper.Set(key, viper.Get(key))
	}
	viper.Set("github-action-event", "")
	setTestEnv(t, "GITHUB_EVENT_NAME", "")
	const entry = "msgid \"git refs exists <ref>\"\nmsgstr \"git refs exist <ref>\"\n"
	file := preparePoFilterTestRepo(t, potCheckPOHeader("#: main.c:42\n"+entry))
	check := func(want CheckResult) {
		t.Helper()
		got := CheckPoFileWithPrompt("en", false, "", &FileRevision{File: file})
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	viper.Set(typos, "none")
	for _, ci := range []string{"", "true"} {
		setTestEnv(t, "GITHUB_ACTIONS", ci)
		for _, mode := range []string{"", "error", "warn", "none"} {
			want := CheckFailed
			if mode == "warn" || mode == "none" {
				want = CheckPassed
			}
			viper.Set(skip, false)
			viper.Set(locations, mode)
			check(want)
			viper.Set(skip, true)
			viper.Set(typos, mode)
			if ci == "true" && mode == "" {
				want = CheckPassed
			}
			check(want)
			viper.Set(typos, "none")
		}
	}
	bin := t.TempDir()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	setTestEnv(t, "REAL_GIT", realGit)
	setTestEnv(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
if test "$3" = ls-files; then
	touch queried
	exit 1
fi
exec "$REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	check(CheckPassed)
	if _, err := os.Stat("queried"); !os.IsNotExist(err) {
		t.Fatal("skip queried index")
	}
	viper.Set(skip, false)
	for _, mode := range []string{"error", "warn", "none"} {
		viper.Set(locations, mode)
		check(CheckError)
	}
	if err := os.WriteFile(file, []byte(potCheckPOHeader("msgid \"unfinished\"\n")), 0644); err != nil {
		t.Fatal(err)
	}
	check(CheckError)
	viper.Set(skip, true)
	check(CheckFailed)
	viper.Set(skip, false)
	if err := os.Remove(filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	check(CheckFailed)
	if err := exec.Command(realGit, "add", "--", file).Run(); err != nil {
		t.Fatal(err)
	}
	check(CheckFailed)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	check(CheckError)
}
