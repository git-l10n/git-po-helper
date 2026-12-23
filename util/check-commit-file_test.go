package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitFileResults(t *testing.T) {
	const teams, po = "po/TEAMS", "po/en.po"
	const valid = "Language:\ten\nLeader:\t\tUser <user@example.org>\n"
	preparePoFilterTestRepo(t, "")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = gitTestEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	write := func(file, body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		git("add", file)
	}
	check := func(file string, want CheckResult, fragment string) {
		t.Helper()
		var d commitFileDiagnostics
		got := d.checkBlob("HEAD", treeChange{path: file}, "", nil)
		var msgs []string
		for _, finding := range d.teams {
			msgs = append(msgs, finding.Message)
		}
		if want == CheckError {
			msgs = d.access
		}
		if got != want || !strings.Contains(strings.Join(msgs, "\n"), fragment) {
			t.Fatalf("%s: got %v, want %v, messages %v", file, got, want, msgs)
		}
	}
	check(teams, CheckError, "fail to checkout")
	check(po, CheckError, "fail to checkout")
	write(teams, valid)
	write(po, potCheckPOHeader("msgid \"a\"\nmsgstr \"b\"\n"))
	git("commit", "--amend", "--no-edit")
	check(teams, CheckPassed, "")
	check(po, CheckPassed, "")
	git("rm", teams)
	git("commit", "-m", "remove teams")
	write(teams, valid)
	write(po, potCheckPOHeader("msgid \"unfinished\"\n"))
	git("commit", "-m", "restore teams")
	check(teams, CheckPassed, "")
	check(po, CheckFailed, "")

	t.Run("parent tree unavailable", func(t *testing.T) {
		bin := t.TempDir()
		script := `#!/bin/sh
case "$1:$2" in
ls-tree:*) exit 1 ;;
cat-file:commit) test "$BAD_HEADER" = yes && exit 0 ;;
esac
exec "$REAL_GIT" "$@"
`
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		setTestEnv(t, "REAL_GIT", realGit)
		setTestEnv(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		setTestEnv(t, "BAD_HEADER", "no")
		check(teams, CheckError, "first parent")
		setTestEnv(t, "BAD_HEADER", "yes")
		check(teams, CheckError, "invalid commit headers")
	})
	check(teams, CheckPassed, "")
	write(teams, valid+"Language:\tde\nLanguage:\tfr\nLeader:\t\tA <a@b.org>\nMembers:\tA <a@b.org>\n")
	git("commit", "-m", "invalid teams")
	check(teams, CheckFailed, "needs a valid Leader")
	check(teams, CheckFailed, "lists the Leader")
	write(teams, valid+"Unknown:\tfield\n")
	git("commit", "-m", "bad syntax")
	check(teams, CheckFailed, "bad syntax")
}
