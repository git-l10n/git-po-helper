package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/git-l10n/git-po-helper/util/utiltest"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

// Serializes CmdUpdate tests that tweak viper global state.
var cmdUpdateTestMu sync.Mutex

func TestCmdUpdate_explicitPoPaths(t *testing.T) {
	if _, err := exec.LookPath("msgmerge"); err != nil {
		t.Skip("msgmerge not in PATH")
	}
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
	}()
	viper.Set("pot-file", potPath)
	viper.Set("check--report-typos", "none")

	t.Run("from project root with po/zh_CN.po", func(t *testing.T) {
		utiltest.Chdir(t, root)
		if !CmdUpdate("po/zh_CN.po") {
			t.Fatal("CmdUpdate(po/zh_CN.po) failed from project root")
		}
		assertZHpoStillTranslated(t, filepath.Join(root, "po", "zh_CN.po"))
	})

	t.Run("from po with zh_CN.po", func(t *testing.T) {
		utiltest.Chdir(t, filepath.Join(root, "po"))
		if !CmdUpdate("zh_CN.po") {
			t.Fatal("CmdUpdate(zh_CN.po) failed from po/")
		}
		assertZHpoStillTranslated(t, filepath.Join(root, "po", "zh_CN.po"))
	})

	t.Run("from po with ./zh_CN.po", func(t *testing.T) {
		utiltest.Chdir(t, filepath.Join(root, "po"))
		if !CmdUpdate("./zh_CN.po") {
			t.Fatal("CmdUpdate(./zh_CN.po) failed from po/")
		}
		assertZHpoStillTranslated(t, filepath.Join(root, "po", "zh_CN.po"))
	})
}

func assertZHpoStillTranslated(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	s := string(b)
	if !strings.Contains(s, `msgid "hello world"`) {
		t.Errorf("expected msgid hello world in %s", path)
	}
	if !strings.Contains(s, `msgstr "你好世界"`) {
		t.Errorf("expected Chinese translation preserved in %s", path)
	}
	if !strings.Contains(s, "Project-Id-Version: Git") {
		t.Errorf("expected Git Project-Id-Version in %s", path)
	}
}

func TestUpdateFormatBatch(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.InfoLevel)
	t.Chdir(t.TempDir())
	defer viper.Set("pot-file", viper.Get("pot-file"))
	viper.Set("pot-file", "messages.pot")
	configs := getMergedProjectPotConfigs()
	defer func() { cachedMergedProjectPotConfigs = configs }()
	cachedMergedProjectPotConfigs = append(configs, &ProjectPotConfig{ProjectName: "batch", MinGettextVersion: "1.1"})
	write := func(name, body string) {
		t.Helper()
		data := strings.Replace(potCheckPOHeader(body), "Git", "batch", 1)
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("messages.pot", "msgid \"added\"\nmsgstr \"\"\n")
	files := []string{"fr.po", "de.po", "zh_CN.po"}
	for _, bad := range []string{"fr", "de", ""} {
		for _, disabled := range []bool{true, false} {
			for _, file := range files {
				write(file, "")
			}
			var calls int
			rule := func(locale string, _ *FormatCoverage, entries []decodedPoEntry, out *FormatFindings) {
				calls++
				if len(entries) != 2 {
					t.Fatalf("%s: expected merged entries", locale)
				}
				if locale == bad {
					out.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Path: entries[1].Path, FirstLine: entries[1].FirstLine, Rule: "format.test"}, Level: log.ErrorLevel})
				}
			}
			inv := &CheckInvocation{NoGoFormatCheck: disabled, formatRules: []poFormatRule{rule}}
			var ok bool
			output := adviceOutput(t, func() { ok = inv.Update(files...) })
			wantCalls, warnings := map[string]int{"fr": 1, "de": 2, "": 3}[bad], 1
			if disabled {
				wantCalls, warnings = 0, 0
			}
			if ok != (disabled || bad == "") || calls != wantCalls || strings.Count(output, "is unverified") != warnings {
				t.Fatalf("bad=%q disabled=%t ok=%t calls=%d: %s", bad, disabled, ok, calls, output)
			}
			for i, file := range files {
				b, err := os.ReadFile(file)
				if err != nil || strings.Contains(string(b), "added") != (disabled || i < wantCalls) {
					t.Fatalf("%s: %s, %v", file, b, err)
				}
			}
		}
	}
}
