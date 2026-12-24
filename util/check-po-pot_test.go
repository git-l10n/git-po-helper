package util

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func TestTranslationStatusAdvice(t *testing.T) {
	id := "https://SENTINEL" + strings.Repeat("x", maxMsgidSampleLen) + "@host/path"
	if got := translationExamples([]GettextEntry{{MsgID: id}}, "").Lines[1]; got != "> https://host/path" {
		t.Errorf("sample leaked or truncated URL: %q", got)
	}
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.ErrorLevel)
	cfg := &ProjectPotConfig{effectiveAction: DefaultPotActionBuild}
	po := &GettextJSON{Entries: []GettextEntry{{MsgID: "review", Fuzzy: true}, {MsgID: "empty"}}}
	pot := &GettextJSON{Entries: []GettextEntry{{MsgID: "review"}, {MsgID: "empty"}}}
	findings, ok := checkUnfinishedPoFile(pot, po, cfg, "po/fr.po", "[po/fr.po]")
	out := adviceOutput(t, func() {
		reportDiagnostics("Incomplete translations found", log.WarnLevel, reportAlways, "[fr.po]", findings)
	})
	if !ok || strings.Count(out, "WARNING") != 2 || !strings.Contains(out, "fuzzy flag") ||
		!strings.Contains(out, "Translate the empty entries") {
		t.Fatal(out)
	}
	for i, id := range []string{"one", "two", "three", "zzz-hidden"} {
		pot.Entries = append(pot.Entries, GettextEntry{MsgID: id, EntryLocation: 10 + i})
	}
	po.Entries = append(po.Entries, GettextEntry{MsgID: "unused"}, GettextEntry{MsgID: "old", Obsolete: true})
	findings, ok = checkUnfinishedPoFile(pot, po, cfg, "po/fr.po", "[po/fr.po]")
	out = adviceOutput(t, func() {
		reportDiagnostics("Incomplete translations found", log.ErrorLevel, reportAlways, "[fr.po]", findings)
	})
	if ok || strings.Count(out, "ERROR") != 4 || strings.Count(out, "Examples:") != 4 ||
		strings.Contains(out, "hidden") || strings.Contains(out, "upstream") {
		t.Fatal(out)
	}
	for _, want := range []string{"4 new", "[POT:12] three", "> ...", "1 obsolete string", "[po/fr.po] unused"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	log.SetLevel(log.DebugLevel)
	detail := translationExamples(pot.Entries, "[po/fr.po@abc1234]")
	if got := detail.Lines[len(detail.Lines)-1]; got != "> [po/fr.po@abc1234:13] zzz-hidden" {
		t.Fatal(detail)
	}
}

func TestTranslationAdviceCommands(t *testing.T) {
	defer viper.Set("pot-file", viper.Get("pot-file"))
	viper.Set("pot-file", "download")
	cfg := &ProjectPotConfig{effectiveAction: DefaultPotActionDownload, DownloadURL: "https://SENTINEL@host/t.pot?token=SENTINEL"}
	path := "-it's $(example).po"
	advice := missingTranslationAdvice(cfg, path)
	out := adviceOutput(t, func() {
		reportDiagnostics("Missing", log.ErrorLevel, reportAlways, "", []diagnostic{{Message: "missing", Details: advice}})
	})
	if strings.Contains(out, "SENTINEL") || !strings.Contains(out, "https://host/t.pot") || !strings.Contains(out, "upstream") {
		t.Fatal(out)
	}
	commands := advice[len(advice)-1].Lines[1:]
	if len(commands) != 2 {
		t.Fatal(commands)
	}
	for i, command := range commands {
		script := "example() { echo expanded; }; set -- " + command + "; printf '%s\\n' \"$@\""
		got, err := exec.Command("sh", "-c", script).Output()
		want := "git-po-helper\n" + []string{"update", "check-po"}[i] + "\n--pot-file=download\n./" + path + "\n"
		if err != nil || string(got) != want {
			t.Fatalf("arguments %q, %v", got, err)
		}
	}
}

func TestComparisonAdvice(t *testing.T) {
	defer viper.Set("pot-file", viper.Get("pot-file"))
	defer log.SetLevel(log.GetLevel())
	po := filepath.Join(t.TempDir(), "fr.po")
	var load templateLoader = func(cfg *ProjectPotConfig, _, _ string) (*GettextJSON, error) {
		switch cfg.GetEffectiveAction() {
		case DefaultPotActionNo:
			t.Fatal("disabled comparison invoked the loader")
		case DefaultPotActionBuild:
			return nil, errors.New("build failed")
		case DefaultPotActionDownload:
			return nil, errors.New("download failed at https://SENTINEL@host/a?token=SENTINEL#SENTINEL")
		}
		if cfg.GetActualPotFile() != "" {
			return nil, os.ErrPermission
		}
		return nil, nil
	}
	check := func(mode string, want CheckResult, expected ...string) {
		t.Helper()
		viper.Set("pot-file", mode)
		var got CheckResult
		out := adviceOutput(t, func() { got = load.checkWithPotFile("HEAD", "Git", po) })
		if got != want || strings.Contains(out, "SENTINEL") {
			t.Fatalf("%s: wrong result or leaked URL components", mode)
		}
		if len(expected) == 0 {
			if out != "" {
				t.Fatal("unexpected comparison diagnostic")
			}
			return
		}
		for _, s := range expected {
			if !strings.Contains(out, s) {
				t.Errorf("missing %q in %q", s, out)
			}
		}
		if strings.Count(out, "Fix:") != 1 || strings.Contains(out, "Skipping translation") != log.IsLevelEnabled(log.InfoLevel) {
			t.Errorf("wrong advice visibility: %s", out)
		}
	}
	log.SetLevel(log.InfoLevel)
	check("no", CheckPassed)
	check("use_if_exist", CheckPassed, "WARNING", "--pot-file=<path>")
	check("explicit.pot", CheckError, "ERROR", "permission denied", "Fix: Check the POT path")
	check("build", CheckError, "build failed", "build command")
	log.SetLevel(log.ErrorLevel)
	check("use_if_exist", CheckPassed)
	check("download", CheckError, "download failed at https://host/a", "network access")
	load = func(*ProjectPotConfig, string, string) (*GettextJSON, error) {
		return &GettextJSON{}, nil
	}
	check("build", CheckError, "failed to read PO", "PO path")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(po, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`msgstr[bad] "invalid"`)
	check("build", CheckError, "failed to parse PO", "Correct the PO syntax")
	write(potCheckPOHeader(""))
	check("build", CheckPassed)
}

func TestTemplateBuildRedaction(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.ErrorLevel)
	cfg := ProjectPotConfig{
		buildDir: t.TempDir(),
		BuildCmd: []string{"sh", "-c", `printf 'fetch https://SENTINEL@host/a?token=SENTINEL\nfailed https://host/b#SENTINEL' >&2; exit 7`},
	}
	out := adviceOutput(t, func() {
		_, err := cfg.BuildPotFile()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 7 {
			t.Fatal("builder failure was lost")
		}
	})
	if strings.Contains(out, "SENTINEL") || !strings.Contains(out, "fetch https://host/a\nfailed https://host/b") {
		t.Fatal("builder diagnostics leaked credentials or lost context")
	}
}

func TestTemplateBuildMarkdown(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.ErrorLevel)
	cfg := ProjectPotConfig{
		buildDir: t.TempDir(),
		BuildCmd: []string{"sh", "-c", "printf '### Fake\\n::warning:: https://SENTINEL@host/a\\n```' >&2; exit 7"},
	}
	var output bytes.Buffer
	raw := adviceOutput(t, func() {
		inv := &CheckInvocation{ReportFormat: "markdown"}
		defer inv.beginCheck()()
		inv.errorTarget.Writer = &output
		if _, err := cfg.BuildPotFile(); err == nil {
			t.Error("builder failure was lost")
		}
		output.WriteString("\n### Summary\n")
	})
	want := "- **Builder:** `### Fake`\n" +
		"- **Builder:** `\\x3a:warning:: https://host/a`\n" +
		"- **Builder:** ```` ``` ````\n\n### Summary\n"
	if strings.Contains(raw, "Fake") || strings.Contains(raw, "```") || output.String() != want {
		t.Fatalf("unexpected builder stderr %q, report %q", raw, output.String())
	}
}

func TestTemplateDownloadProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("template"))
	}))
	defer server.Close()
	cfg := ProjectPotConfig{DownloadURL: server.URL + "/git.pot"}
	out := adviceOutput(t, func() {
		if err := cfg.httpDownload(filepath.Join(t.TempDir(), "git.pot"), true); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "Download git.pot") || !strings.HasSuffix(out, "100%\r\n") {
		t.Fatalf("missing download progress on stderr: %q", out)
	}
}

func TestTemplateDownloadRedaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "SENTINEL" {
			t.Error("request URL was modified")
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	cfg := ProjectPotConfig{DownloadURL: strings.Replace(server.URL, "://", "://SENTINEL:SENTINEL@", 1) + "/a?token=SENTINEL#SENTINEL"}
	defer log.SetLevel(log.GetLevel())
	defer log.SetOutput(log.StandardLogger().Out)
	log.SetLevel(log.DebugLevel)
	out := adviceOutput(t, func() {
		log.SetOutput(os.Stderr)
		_, err := cfg.DownloadPotFile()
		if err == nil {
			t.Fatal("expected HTTP failure")
		}
		reportComparisonFailure("HEAD", "fr.po", err.Error(), "Retry")
	})
	if strings.Contains(out, "SENTINEL") || !strings.Contains(out, "will download "+server.URL+"/a") ||
		!strings.Contains(out, "status: 403") {
		t.Fatal("download logs leaked credentials or omitted failure context")
	}
}

func TestTemplateCacheKeys(t *testing.T) {
	calls := 0
	var load templateLoader = func(*ProjectPotConfig, string, string) (*GettextJSON, error) {
		calls++
		return &GettextJSON{}, nil
	}
	cache := load.cached()
	cfg := ProjectPotConfig{effectiveAction: DefaultPotActionBuild, ProjectName: "Git",
		buildDir: "/a", BuildCmd: []string{"make", "pot"}, potFilename: "/a/git.pot"}
	check := func(want int) {
		t.Helper()
		first, err := cache(&cfg, cfg.ProjectName, "en.po")
		second, other := cache(&cfg, cfg.ProjectName, "de.po")
		if err != nil || other != nil || first != second || calls != want {
			t.Fatalf("expected %d loads, got %d (%v, %v)", want, calls, err, other)
		}
	}
	check(1)
	cfg.buildDir = "/b"
	check(2)
	cfg.potFilename = "/b/git.pot"
	check(3)
	cfg.BuildCmd = []string{"make pot"}
	check(4)
	cfg.ProjectName = "Other"
	check(5)
	cfg.effectiveAction = DefaultPotActionUseIfExist
	check(6)
	cfg.SetActualPotFile(cfg.potFilename)
	check(7)
	cfg.effectiveAction, cfg.DownloadURL = DefaultPotActionDownload, "http://localhost/a"
	check(8)
	cfg.DownloadURL = "http://localhost/b"
	check(9)
}

func TestCheckPoTemplateBatch(t *testing.T) {
	for _, key := range []string{"pot-file", "check--no-check-filter"} {
		defer viper.Set(key, viper.Get(key))
	}
	viper.Set("check--no-check-filter", true)
	const entry = "msgid \"A\"\nmsgstr \"a\"\n"
	data := potCheckPOHeader(entry)
	a, b, tmp := t.TempDir(), t.TempDir(), t.TempDir()
	setTestEnv(t, "TMPDIR", tmp)
	write := func(dir, name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	writePO := func(dir, name string) string {
		return write(dir, name, gitCatalogFixture(name, entry))
	}
	en, de, fr := writePO(a, "en.po"), writePO(a, "de.po"), writePO(b, "fr.po")
	cfg := findProjectByName(getMergedProjectPotConfigs(), "Git")
	old := *cfg
	defer func() { *cfg = old }()
	viper.Set("pot-file", "build")
	cfg.BuildDirRel = "."
	cfg.BuildCmd = []string{"sh", "-c", "echo run >>count"}
	for _, dir := range []string{a, b} {
		write(dir, "git.pot", data)
	}
	if CmdCheckPo(fr, en, de, en) != CheckPassed {
		t.Fatal("build batch failed")
	}
	for _, dir := range []string{a, b} {
		count, err := os.ReadFile(filepath.Join(dir, "count"))
		pot, readErr := os.ReadFile(filepath.Join(dir, "git.pot"))
		if err != nil || readErr != nil || string(count) != "run\n" || string(pot) != data {
			t.Fatalf("build count or template changed in %s: %q %v %v", dir, count, err, readErr)
		}
	}
	viper.Set("pot-file", "download")
	setTestEnv(t, "GITHUB_ACTIONS", "true") // Suppress the progress timer.
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch atomic.AddInt32(&calls, 1) {
		case 1:
			_, _ = w.Write([]byte("<html>bad response</html>"))
		default:
			_, _ = w.Write([]byte(data))
		}
	}))
	defer server.Close()
	cfg.DownloadURL = server.URL
	check := func(want CheckResult, total int32) {
		t.Helper()
		got := CmdCheckPo(en, de, fr)
		if n := atomic.LoadInt32(&calls); n != total || got != want {
			t.Fatalf("got %v after %d requests, want %v after %d", got, n, want, total)
		}
		if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
			t.Fatalf("temporary files: %v (%v)", files, err)
		}
	}
	check(CheckError, 2)
	check(CheckPassed, 3)
	write(a, "en.po", gitCatalogFixture("en.po", ""))
	check(CheckFailed, 4)
}

func TestCommitTemplateBatch(t *testing.T) {
	const revision = "HEAD~0"
	data := potCheckPOHeader("msgid \"A\"\nmsgstr \"a\"\n")
	other := strings.ReplaceAll(potCheckPOHeader("msgid \"B\"\nmsgstr \"b\"\n"), "Git", "Gitk")
	preparePoFilterTestRepo(t, data)
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{"po/test.po", "po/de.po", "po/fr.po"}
	write(files[1], data)
	write(files[2], data)
	write("po/it.po", other)
	for _, args := range [][]string{{"add", "po"}, {"commit", "-m", "l10n: add translations"}} {
		cmd := exec.Command("git", args...)
		cmd.Env = gitTestEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	// The working copy should not determine the project at the tip.
	write(files[1], other)
	defer viper.Set("pot-file", viper.Get("pot-file"))
	tmp := t.TempDir()
	setTestEnv(t, "TMPDIR", tmp)
	setTestEnv(t, "GITHUB_ACTIONS", "true")
	cfg := findProjectByName(getMergedProjectPotConfigs(), "Git")
	gitk := findProjectByName(getMergedProjectPotConfigs(), "Gitk")
	old, oldOther := *cfg, *gitk
	defer func() { *cfg, *gitk = old, oldOther }()
	cfg.BuildCmd = []string{"sh", "-c", "echo run >>count"}
	write("po/git.pot", data)
	viper.Set("pot-file", "build")
	if CheckUnfinishedPoFiles(revision, files) != CheckPassed {
		t.Fatal("build batch failed")
	}
	for path, want := range map[string]string{"count": "run\n", "po/git.pot": data, files[1]: other} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v", path, got, err)
		}
	}

	var calls, otherCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gitk" {
			atomic.AddInt32(&otherCalls, 1)
			_, _ = w.Write([]byte(other))
		} else if atomic.AddInt32(&calls, 1) == 1 {
			http.Error(w, "retry", http.StatusServiceUnavailable)
		} else {
			_, _ = w.Write([]byte(data))
		}
	}))
	defer server.Close()
	cfg.DownloadURL, gitk.DownloadURL = server.URL, server.URL+"/gitk"
	check := func(paths []string, want CheckResult, requests, others int32) {
		t.Helper()
		got := CheckUnfinishedPoFiles(revision, paths)
		n, m := atomic.LoadInt32(&calls), atomic.LoadInt32(&otherCalls)
		if got != want || n != requests || m != others {
			t.Fatalf("got %v, requests %d/%d, want %v, %d/%d", got, n, m, want, requests, others)
		}
		if entries, err := os.ReadDir(tmp); err != nil || len(entries) > 0 {
			t.Fatalf("temporary files: %v (%v)", entries, err)
		}
	}
	viper.Set("pot-file", "download")
	check(nil, CheckPassed, 0, 0)
	check(files, CheckError, 2, 0) // retry succeeds, third translation reuses it
	check(files, CheckPassed, 3, 0)
	check(append([]string{"po/it.po"}, files...), CheckPassed, 4, 1)
	check([]string{"po/missing.po", files[0], "po/it.po"}, CheckError, 5, 2)
	viper.Set("pot-file", "no")
	check(files, CheckPassed, 5, 2)
	// The same inherited Gitk declaration must use Git's template locally.
	viper.Set("pot-file", "download")
	s := checkSession{policy: localGitProject, invocation: &CheckInvocation{NoGoFormatCheck: true}}
	out := adviceOutput(t, func() {
		if got := s.checkUnfinishedBlobs(revision, []string{"po/it.po"}, nil); got != CheckFailed {
			t.Errorf("local comparison: got %v", got)
		}
	})
	if strings.Count(out, "header.project") != 1 || !strings.Contains(out, "1 new") ||
		atomic.LoadInt32(&calls) != 6 || atomic.LoadInt32(&otherCalls) != 2 {
		t.Fatal(out)
	}
}

func TestExplicitTemplateLoad(t *testing.T) {
	for _, key := range []string{"pot-file", "check--no-check-filter"} {
		defer viper.Set(key, viper.Get(key))
	}
	viper.Set("check--no-check-filter", true)
	dir := t.TempDir()
	po, pot := filepath.Join(dir, "en.po"), filepath.Join(dir, "test.pot")
	data := []byte(potCheckPOHeader("msgid \"A\"\nmsgstr \"a\"\n"))
	for _, path := range []string{po, pot} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(option string, compare, failRead bool, want CheckResult, calls int) {
		t.Helper()
		viper.Set("pot-file", option)
		count := 0
		var load templateLoader = func(cfg *ProjectPotConfig, project, file string) (*GettextJSON, error) {
			count++
			if failRead {
				return nil, &os.PathError{Op: "read", Path: pot, Err: os.ErrPermission}
			}
			return loadTemplate(cfg, project, file)
		}
		got := load.checkPoFileWithPrompt("en", compare, "", &FileRevision{File: po})
		if got != want || count != calls {
			t.Fatalf("%s: result %v, loads %d, want %v/%d", option, got, count, want, calls)
		}
	}
	check(pot, true, false, CheckPassed, 1)
	if err := os.WriteFile(po, data[:len(data)-2], 0600); err != nil {
		t.Fatal(err)
	}
	check(pot, true, true, CheckError, 1)
	check(pot, true, false, CheckFailed, 1)
	check(pot, false, false, CheckFailed, 0)
	for _, opt := range []string{"no", "auto", "build", "download", "use_if_exist"} {
		check(opt, true, false, CheckFailed, 0)
	}
}

func TestProjectPotIsolation(t *testing.T) {
	var prior interface{}
	if viper.IsSet("pot-file") {
		prior = viper.Get("pot-file")
	}
	defer viper.Set("pot-file", prior)
	viper.Set("pot-file", "use_if_exist")
	a, b := t.TempDir(), t.TempDir()
	for _, project := range []string{"Git", "UnknownProject"} {
		first := GetProjectPotConfig(project, filepath.Join(a, "en.po"))
		first.SetActualPotFile(filepath.Join(a, "git.pot"))
		second := GetProjectPotConfig(project, filepath.Join(b, "fr.po"))
		if first.GetActualPotFile() != filepath.Join(a, "git.pot") || second.GetActualPotFile() != "" {
			t.Errorf("%s: paths after second lookup: %q, %q", project, first.GetActualPotFile(), second.GetActualPotFile())
		}
		if project == "Git" && (first.potFilename != filepath.Join(a, "git.pot") || second.potFilename != filepath.Join(b, "git.pot")) {
			t.Errorf("inferred paths: %q, %q", first.potFilename, second.potFilename)
		}
	}
}

func TestDownloadedPotCleanup(t *testing.T) {
	var prior interface{}
	if viper.IsSet("pot-file") {
		prior = viper.Get("pot-file")
	}
	defer viper.Set("pot-file", prior)
	dir := t.TempDir()
	po := filepath.Join(dir, "fr.po")
	data := []byte(potCheckPOHeader("msgid \"A\"\nmsgstr \"a\"\n"))
	if err := os.WriteFile(po, data, 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(data)
	}))
	defer server.Close()
	cfg := findProjectByName(getMergedProjectPotConfigs(), "Git")
	oldURL := cfg.DownloadURL
	defer func() { cfg.DownloadURL = oldURL }()
	cfg.DownloadURL = server.URL
	tmp := t.TempDir()
	setTestEnv(t, "TMPDIR", tmp)
	viper.Set("pot-file", "download")
	for file, want := range map[string]CheckResult{po: CheckPassed, po + ".missing": CheckError} {
		if got := CheckWithPotFile("HEAD", "Git", file); got != want {
			t.Fatalf("%s: got %v, want %v", file, got, want)
		}
		if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
			t.Fatalf("temporary files after checking %s: %v, %v", file, entries, err)
		}
	}
	pot := filepath.Join(tmp, "explicit.pot")
	if err := os.WriteFile(pot, data, 0600); err != nil {
		t.Fatal(err)
	}
	viper.Set("pot-file", pot)
	if CheckWithPotFile("HEAD", "Git", po) != CheckPassed || !Exist(pot) {
		t.Fatal("explicit template must survive comparison")
	}
}

func TestComparisonDiagnostics(t *testing.T) {
	var prior interface{}
	if viper.IsSet("pot-file") {
		prior = viper.Get("pot-file")
	}
	defer viper.Set("pot-file", prior)
	const po, absent = "po/test.po", "po/missing.po"
	const entry = "msgid \"A\"\nmsgstr \"a\"\n\n"
	preparePoFilterTestRepo(t, potCheckPOHeader(entry))
	viper.Set("pot-file", "required.pot")
	write := func(body string) {
		if err := os.WriteFile("required.pot", []byte(potCheckPOHeader(body)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(entry + "msgid \"B\"\nmsgstr \"\"\n")
	verify := func(run func() CheckResult, reason string, missing bool) {
		t.Helper()
		file, err := os.CreateTemp(t.TempDir(), "stderr")
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		defer func() { os.Stderr = old; refreshReportColors() }()
		os.Stderr = file
		got := run()
		file.Close()
		data, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		out := string(data)
		if got != CheckError || !strings.Contains(out, reason) ||
			strings.Count(out, "Skipping translation completeness and entry order checks") != 1 ||
			strings.Contains(out, "Incomplete translations found") != missing {
			t.Fatalf("result %v, diagnostics %q", got, out)
		}
	}
	for _, files := range [][]string{{po, absent}, {absent, po}} {
		verify(func() CheckResult { return CheckUnfinishedPoFiles("HEAD~0", files) },
			"[po/missing.po@HEAD~0]", true)
	}
	verify(func() CheckResult { return CheckWithPotFile("HEAD~0", "Git", absent) }, "failed to check out", false)
	verify(func() CheckResult { return CheckWithPotFile("HEAD", "Git", absent) }, "failed to read PO", false)
	if CheckUnfinishedPoFiles("HEAD~0", []string{po}) != CheckFailed {
		t.Fatal("expected missing entry")
	}
	write(entry)
	if CheckUnfinishedPoFiles("HEAD~0", []string{po}) != CheckPassed {
		t.Fatal("expected recovery")
	}
}

func TestPotCheckResults(t *testing.T) {
	var prior interface{}
	if viper.IsSet("pot-file") {
		prior = viper.Get("pot-file")
	}
	defer viper.Set("pot-file", prior)

	dir := t.TempDir()
	pot := filepath.Join(dir, "required.pot")
	po := filepath.Join(dir, "fr.po")
	absent := filepath.Join(dir, "missing.po")
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want CheckResult, files ...string) {
		t.Helper()
		if got := CheckUnfinishedPoFiles("HEAD", files); got != want {
			t.Fatalf("%v: got %v, want %v", files, got, want)
		}
	}
	const a = "msgid \"A\"\nmsgstr \"a\"\n\n"
	const b = "msgid \"B\"\nmsgstr \"b\"\n\n"
	write(po, potCheckPOHeader(a))
	viper.Set("pot-file", "no")
	check(CheckPassed, absent)
	viper.Set("pot-file", "use_if_exist")
	check(CheckPassed, po)
	viper.Set("pot-file", pot)
	check(CheckError, po)
	write(pot, "{invalid")
	check(CheckError, po)
	for _, tail := range []string{"not-a-declaration\n", `msgid "B"`, `msgid "unfinished`} {
		write(pot, potCheckPOHeader(a+tail))
		check(CheckError, po)
	}
	write(pot, potCheckPOHeader(a))
	check(CheckPassed, po)
	write(pot, potCheckPOHeader("msgid \"A\" \"\"\nmsgstr \"\"\n"))
	check(CheckPassed, po)
	write(pot, potCheckPOHeader(a+b))
	check(CheckFailed, po)
	check(CheckError, po, absent)
	check(CheckError, absent, po)
	write(po, potCheckPOHeader(b+a))
	check(CheckFailed, po)
	write(po, potCheckPOHeader(a+b))
	check(CheckPassed, po)
}

func mustParsePOJSON(t *testing.T, content string) *GettextJSON {
	t.Helper()
	j, err := LoadFileToGettextJSON([]byte(content), "test.po")
	if err != nil {
		t.Fatalf("LoadFileToGettextJSON: %v", err)
	}
	return j
}

func gitCatalogFixture(path, body string) string {
	if locale, ok := strings.CutSuffix(filepath.Base(path), ".po"); ok {
		return `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Language: ` + locale + `\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"

` + body
	}
	return potCheckPOHeader(body)
}

func TestGitCatalogFixture(t *testing.T) {
	const body = "msgid \"A\"\nmsgstr \"a\"\n"
	for _, path := range []string{"po/fr.po", "po/pt_PT.po"} {
		checkReplayHeader(t, path, []byte(gitCatalogFixture(path, body)), "-")
	}
	checkReplayHeader(t, "po/pt_PT.po", []byte(gitCatalogFixture("pt.po", body)), "pt")
	pot := gitCatalogFixture("git.pot", body)
	if strings.Contains(pot, "Language:") || validateGitProject([]byte(pot)) != nil {
		t.Fatal(pot)
	}
}

func potCheckPOHeader(extra string) string {
	return `msgid ""
msgstr ""
"Project-Id-Version: Git\n"
"Content-Type: text/plain; charset=UTF-8\n"

` + extra
}

func TestEntryOrderFix(t *testing.T) {
	for _, path := range []string{"po/$(example).po", "po/a b.po", "po/a\nb.po", "po/a;exit.po", "po/../en.po"} {
		fix := entryOrderFix("Git", path)
		if len(fix.Lines) != 2 || fix.Lines[1] != "make po-update PO_FILE=po/XX.po" || !strings.Contains(fix.Lines[0], "replace XX") {
			t.Errorf("unsafe advice for %q: %v", path, fix)
		}
	}
	fix := entryOrderFix("git", "po/zh_CN.po")
	if len(fix.Lines) != 2 || fix.Lines[1] != "make po-update PO_FILE=po/zh_CN.po" {
		t.Errorf("missing Git command: %v", fix)
	}
}

func TestEntryOrderReportMinimumMoves(t *testing.T) {
	catalog := func(ids string) *GettextJSON {
		c := &GettextJSON{}
		for _, id := range ids {
			c.Entries = append(c.Entries, GettextEntry{MsgID: string(id)})
		}
		return c
	}
	pot := catalog("ABCDE")
	template, err := indexMessages(pot.Entries)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ po, moves string }{
		{"ABXDE", ""},     // Missing C and extra X do not affect order.
		{"EABCD", "E"},    // One early entry must not implicate the rest.
		{"EXABD", "E"},    // Ignore gaps on both sides.
		{"CDEAB", "AB"},   // Keep the longer block.
		{"DAEBC", "DE"},   // Reconstruct a consistent subsequence.
		{"EDCBA", "EDCB"}, // Pick a deterministic solution among ties.
	} {
		po := catalog(tc.po)
		for i := range po.Entries {
			po.Entries[i].EntryLocation = 10 + i
		}
		idx, err := indexMessages(po.Entries)
		if err != nil {
			t.Fatal(err)
		}
		var moved string
		for _, e := range template.compare(idx).order {
			moved += e.MsgID
		}
		if moved != tc.moves {
			t.Errorf("%s: moved %q, want %q", tc.po, moved, tc.moves)
		}
		got, ok := checkPoEntryOrder(pot, po, "Demo", "fr.po", "[fr.po]")
		if ok != (tc.moves == "") {
			t.Fatalf("%s: unexpected order status %v", tc.po, ok)
		}
		if !ok {
			expected := catalog(tc.moves)
			for i, e := range expected.Entries {
				expected.Entries[i].EntryLocation = 10 + strings.Index(tc.po, e.MsgID)
			}
			want, _ := orderFindings(expected.Entries, "Demo", "fr.po", "[fr.po]")
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: generic report %v, want %v", tc.po, got, want)
			}
		}
	}
}

func TestCheckPoEntryOrder(t *testing.T) {
	tests := []struct {
		name    string
		pot     string
		po      string
		wantOK  bool
		wantSub string // substring expected in errors when !wantOK
	}{
		{
			name: "same order",
			pot: potCheckPOHeader(`msgid "Hello"
msgstr ""

msgid "World"
msgstr ""
`),
			po: potCheckPOHeader(`msgid "Hello"
msgstr "你好"

msgid "World"
msgstr "世界"
`),
			wantOK: true,
		},
		{
			name: "reversed common entries",
			pot: potCheckPOHeader(`msgid "Hello"
msgstr ""

msgid "World"
msgstr ""
`),
			po: potCheckPOHeader(`msgid "World"
msgstr "世界"

msgid "Hello"
msgstr "你好"
`),
			wantOK:  false,
			wantSub: "out of order",
		},
		{
			name: "POT-only entries ignored",
			pot: potCheckPOHeader(`msgid "Hello"
msgstr ""

msgid "OnlyInPOT"
msgstr ""

msgid "World"
msgstr ""
`),
			po: potCheckPOHeader(`msgid "Hello"
msgstr "你好"

msgid "World"
msgstr "世界"
`),
			wantOK: true,
		},
		{
			name: "PO-only entries ignored",
			pot: potCheckPOHeader(`msgid "Hello"
msgstr ""

msgid "World"
msgstr ""
`),
			po: potCheckPOHeader(`msgid "Hello"
msgstr "你好"

msgid "OnlyInPO"
msgstr "仅 PO"

msgid "World"
msgstr "世界"
`),
			wantOK: true,
		},
		{
			name: "obsolete entries ignored for order",
			pot: potCheckPOHeader(`msgid "Hello"
msgstr ""

msgid "World"
msgstr ""
`),
			po: potCheckPOHeader(`msgid "Hello"
msgstr "你好"

#~ msgid "Obsolete"
#~ msgstr "过时"

msgid "World"
msgstr "世界"
`),
			wantOK: true,
		},
		{
			name: "msgctxt distinguishes entries",
			pot: potCheckPOHeader(`msgctxt "ctx1"
msgid "File"
msgstr ""

msgctxt "ctx2"
msgid "File"
msgstr ""
`),
			po: potCheckPOHeader(`msgctxt "ctx2"
msgid "File"
msgstr "文件2"

msgctxt "ctx1"
msgid "File"
msgstr "文件1"
`),
			wantOK:  false,
			wantSub: "out of order",
		},
		{
			name: "msgctxt same order",
			pot: potCheckPOHeader(`msgctxt "ctx1"
msgid "File"
msgstr ""

msgctxt "ctx2"
msgid "File"
msgstr ""
`),
			po: potCheckPOHeader(`msgctxt "ctx1"
msgid "File"
msgstr "文件1"

msgctxt "ctx2"
msgid "File"
msgstr "文件2"
`),
			wantOK: true,
		},
		{
			name: "middle pair swapped among longer list",
			pot: potCheckPOHeader(`msgid "A"
msgstr ""

msgid "B"
msgstr ""

msgid "C"
msgstr ""

msgid "D"
msgstr ""
`),
			po: potCheckPOHeader(`msgid "A"
msgstr "a"

msgid "C"
msgstr "c"

msgid "B"
msgstr "b"

msgid "D"
msgstr "d"
`),
			wantOK:  false,
			wantSub: "out of order",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			potJ := mustParsePOJSON(t, tt.pot)
			poJ := mustParsePOJSON(t, tt.po)
			msgs, ok := checkPoEntryOrder(potJ, poJ, "Demo", "po/fr.po", "[po/fr.po]")
			if ok != tt.wantOK {
				t.Errorf("checkPoEntryOrder() ok = %v, want %v; msgs=%v", ok, tt.wantOK, msgs)
			}
			if !tt.wantOK {
				joined := adviceOutput(t, func() {
					reportDiagnostics("Entry order mismatch", log.ErrorLevel, reportAlways, "[fr.po]", msgs)
				})
				if !strings.Contains(joined, tt.wantSub) || !strings.Contains(joined, "POT template") ||
					strings.Contains(joined, "make po-update") || strings.Count(joined, "ERROR") != 1 {
					t.Errorf("checkPoEntryOrder() msgs = %q, want substring %q", joined, tt.wantSub)
				}
			} else if len(msgs) != 0 {
				t.Errorf("checkPoEntryOrder() got msgs %v, want none", msgs)
			}
		})
	}
}
