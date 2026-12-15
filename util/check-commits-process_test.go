package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/repository"
)

func TestCommitPipes(t *testing.T) {
	cmd := exec.Command("sh", "-c", "printf '%0100000d' 1")
	if _, err := scanRevisions(cmd, ""); err == nil || cmd.ProcessState == nil {
		t.Fatalf("long rev-list line: %v, %v", err, cmd.ProcessState)
	}
	cmd = exec.Command("sh", "-c", "exit 0")
	if _, err := sendBlobIDs(cmd, []string{strings.Repeat("a", 1<<20)}); err == nil || cmd.ProcessState == nil {
		t.Fatalf("closed fetch pipe: %v, %v", err, cmd.ProcessState)
	}
}

func TestCommitResults(t *testing.T) {
	preparePoFilterTestRepo(t, "")
	if CmdCheckCommits("HEAD..HEAD") != CheckPassed {
		t.Fatal("empty range failed")
	}
	decline := func(string, string) string { return "no" }
	if checkCommitRange(nil, []string{"HEAD", "HEAD"}, 1, true, decline) != CheckError {
		t.Fatal("cancellation did not stop the check")
	}
	if CmdCheckCommits("HEAD") != CheckFailed {
		t.Fatal("missing prefix and sign-off should be findings")
	}
	if checkCommits("HEAD", "invalid-object") != CheckError {
		t.Fatal("object read failure must take priority over findings")
	}
	if checkCommitLog("invalid-object") != CheckError {
		t.Fatal("unreadable commit log")
	}
	setTestEnv(t, "MAX_COMMITS", "0")
	if CmdCheckCommits("HEAD") != CheckError {
		t.Fatal("invalid limit")
	}
}

func TestCommitPrefetchFallback(t *testing.T) {
	preparePoFilterTestRepo(t, "")
	setTestEnv(t, "GIT_CONFIG_GLOBAL", os.DevNull)
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		setTestEnv(t, "GIT_"+role+"_NAME", "Example User")
		setTestEnv(t, "GIT_"+role+"_EMAIL", "user@example.com")
	}
	for _, args := range [][]string{{"commit", "--allow-empty", "-s", "-m", "l10n: test"}, {"config", "remote.origin.promisor", "true"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	repository.OpenRepository(".")
	bin := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	setTestEnv(t, "REAL_GIT", git)
	setTestEnv(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
case "$1:$2" in
rev-list:--objects) echo '?missing'; exit 0 ;;
-c:fetch.negotiationAlgorithm=noop) exit 1 ;;
diff-tree:*) test "$FAIL_TREE" = yes && exit 1 ;;
esac
exec "$REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if CmdCheckCommits("invalid-ref") != CheckError || fetchBlobsInPartialClone(nil) == nil {
		t.Fatal("expected enumeration and prefetch failures")
	}
	for _, fail := range []string{"no", "yes", "no"} {
		setTestEnv(t, "FAIL_TREE", fail)
		want := CheckPassed
		if fail == "yes" {
			want = CheckError
		}
		if CmdCheckCommits("HEAD^..HEAD") != want {
			t.Fatalf("unexpected fallback with FAIL_TREE=%s", fail)
		}
	}
}
