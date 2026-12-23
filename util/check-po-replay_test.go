package util

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
)

func replayGit(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	cmd.Env = append(gitTestEnv(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_NO_REPLACE_OBJECTS=1")
	return cmd.Output()
}

var replayPO = regexp.MustCompile(`(?m)^100(?:644|755) blob ([0-9a-f]{40})\t(po/[^/\n]+\.po)$`)

func replayTree(repo, commit string, rows []string, visit func([]string, []byte)) error {
	tree, err := replayGit(repo, "ls-tree", "-r", commit, "--", "po/")
	if err != nil {
		return err
	}
	files := replayPO.FindAllStringSubmatch(string(tree), -1)
	if len(files) == 0 || len(files) != len(rows) {
		return fmt.Errorf("%s: found %d files for %d rows", commit, len(files), len(rows))
	}
	for i, f := range files {
		row := strings.Split(rows[i], "|")
		if len(row) != 8 || row[2] != f[2] || row[3] != f[1] {
			return fmt.Errorf("unexpected file %v", f)
		}
		data, err := replayGit(repo, "cat-file", "blob", f[1])
		if err != nil {
			return err
		}
		hash := sha1.New()
		fmt.Fprintf(hash, "blob %d\x00", len(data))
		hash.Write(data)
		if fmt.Sprintf("%x", hash.Sum(nil)) != f[1] {
			return fmt.Errorf("corrupt blob %s", f[1])
		}
		visit(row, data)
	}
	return nil
}

func TestFrozenTree(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) string {
		out, err := replayGit(repo, args...)
		if err != nil {
			t.Fatal(args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "--object-format=sha1")
	if err := os.MkdirAll(repo+"/po/sub", 0755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"fr.po", "sub/de.po", "git.pot"} {
		if err := os.WriteFile(repo+"/po/"+path, []byte("old"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	commit := func() { git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "test") }
	commit()
	oid, blob := git("rev-parse", "HEAD"), git("rev-parse", "HEAD:po/fr.po")
	row := "|test|po/fr.po|" + blob + "|0/0|0|-|"
	check := func(line string, ok bool) {
		var got string
		err := replayTree(repo, oid, []string{line}, func(_ []string, data []byte) { got = string(data) })
		if (err == nil) != ok || ok && got != "old" {
			t.Fatal(line, err, got)
		}
	}
	git("rm", "po/fr.po")
	commit()
	check(row, true)
	check(row, true)
	check(strings.Replace(row, blob, oid, 1), false)
	check(row, true)
}

func TestFrozenHeaders(t *testing.T) {
	repo, manifest := os.Getenv("HEADER_REPO"), os.Getenv("HEADER_MANIFEST")
	if repo == "" && manifest == "" {
		t.Skip("external Git corpus")
	}
	doc, err := os.ReadFile(manifest)
	if err != nil || repo == "" {
		t.Fatal("need HEADER_REPO and readable HEADER_MANIFEST", err)
	}
	_, rest, _ := strings.Cut(string(doc), "|---|---|---|---|---|---|\n")
	table, _, end := strings.Cut(rest, "\n<!-- end -->")
	if !end || fmt.Sprintf("%x", sha256.Sum256([]byte(table))) != "7cc3d8c1f23487267ac27bcaa59db954afe9df7e080a2457e584ecf5d0ba4267" {
		t.Fatal("changed or incomplete manifest")
	}
	rows := strings.Split(table, "\n")
	for len(rows) > 0 {
		head := strings.Split(rows[0], "|")
		n := 1
		for n < len(rows) && strings.HasPrefix(rows[n], "|"+head[1]+"|po/") {
			n++
		}
		if fmt.Sprint(n-1) != head[2] {
			t.Fatal(head)
		}
		err := replayTree(repo, head[3], rows[1:n], func(row []string, data []byte) {
			checkReplayHeader(t, row[2], data, row[6])
			compareReplayOutput(t, row, data)
		})
		if err != nil {
			t.Fatal(head, err)
		}
		rows = rows[n:]
	}
}

func compareReplayOutput(t *testing.T, row []string, data []byte) {
	if os.Getenv("HEADER_BASE") == "" && os.Getenv("HEADER_GENERIC") == "" {
		return
	}
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/po", 0755); err != nil {
		t.Fatal(err)
	}
	writeReviewCheckFile(t, dir+"/"+row[2], string(data))
	run := func(binary string, extra ...string) (int, []byte) {
		args := []string{"check-po", "--pot-file=no", "--report-typos=none", "--no-check-filter"}
		cmd := exec.Command(os.Getenv(binary), append(append(args, extra...), row[2])...)
		cmd.Dir = dir
		cmd.Env = append(gitTestEnv(), "LC_ALL=C")
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode(), out
	}
	a, old := run("HEADER_BASE")
	b, newOutput := run("HEADER_GENERIC", "--policy=generic")
	def, output := run("HEADER_GENERIC")
	mismatches := strings.Count(row[6], "pt")
	projects := strings.Count(row[6], "Gitk")
	if projects == 0 {
		// The only permitted change in the frozen catalogs is a new
		// Language diagnostic for three historical Portuguese files.
		filtered := output
		if mismatches == 1 {
			change := regexp.MustCompile(`(?m)^❌ PO format compatibility\n    ERROR +\[po/pt_PT\.po:\d+\] +header\.locale-mismatch expected Language "pt_PT", got "pt" \[Git\]\n`)
			filtered = change.ReplaceAll(output, nil)
		}
		if !bytes.Equal(filtered, old) {
			t.Errorf("%v unexpected default change: %s vs %s", row, old, output)
		}
	}
	if def != max(a, mismatches, projects) || bytes.Count(output, []byte("header.locale-mismatch")) != mismatches ||
		bytes.Count(output, []byte("header.project")) != projects {
		t.Errorf("%v default exit %d: %s", row, def, output)
	}
	if a != b || !bytes.Equal(old, newOutput) || fmt.Sprintf("%d/%d", a, b) != row[4] || fmt.Sprint(bytes.Count(old, []byte("    ERROR "))) != row[5] {
		t.Errorf("%v: %s vs %s", row, old, newOutput)
	}
}

func checkReplayHeader(t *testing.T, path string, data []byte, want string) {
	entries, err := decodePoCatalog(path, "", data)
	if err != nil {
		t.Fatal(path, err)
	}
	h, issues := checkGitDeclarations(entries, false)
	if advice := headerAdvice(h, func() time.Time {
		return time.Date(2026, 12, 23, 3, 27, 39, 0, time.UTC)
	}); len(advice) != 0 {
		t.Errorf("%s: unexpected advice at freeze time: %v", path, advice)
	}
	locale, language := checkGitLocale(path, h)
	issues = append(issues, language...)
	issues = append(issues, checkGitMIME(h)...)
	issues = append(issues, checkGitUTF8(data, entries)...)
	var a poAssessment
	a.mergeGit(path, "", data, entries, issues)
	if want == "-" && h != nil && len(issues) == 0 && a.status == 0 {
		return
	}
	if len(issues) == 1 && len(a.findings.items) == 1 && a.status == 1 && issues[0].level == log.ErrorLevel {
		i := issues[0]
		if want == "pt" && locale.raw == "pt" && i.field == "Language" && i.rule == "header.locale-mismatch" ||
			want == "Gitk" && i.field == "Project-Id-Version" && i.rule == "header.project" {
			return
		}
	}
	t.Errorf("%s: expected %s, got %+v", path, want, issues)
}

func TestReplayGitk(t *testing.T) {
	data := []byte(strings.Replace(quotedMIME, "Charset = \\\"utf-8\\\"", "charset=UTF-8", 1))
	data = bytes.Replace(data, []byte("msgctxt \"context\"\n"), nil, 1)
	checkReplayHeader(t, "po/fr.po", data, "Gitk")
	compareReplayOutput(t, []string{2: "po/fr.po", 4: "0/0", "0", "Gitk"}, data)
	compareReplayOutput(t, []string{2: "po/git.pot", 4: "2/2", "0", "Gitk"}, data)
	if a := assessGitPot("po/git.pot", "", data, []string{"core.ignoreCase"}, nil); a.status() != CheckFailed || len(a.project) != 1 || len(a.mismatches) != 0 {
		t.Fatal(a)
	}
	entries, err := decodePoCatalog("po/fr.po", "", data)
	if _, issues := genericProject.declarations(entries, false); err != nil || len(issues) != 0 {
		t.Fatal(err, issues)
	}
	if _, err := loadRequiredTemplate(data, "po/git.pot"); err != nil {
		t.Fatal(err)
	}
}
