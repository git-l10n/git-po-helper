package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/repository"
	"github.com/spf13/viper"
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
	if checkCommitRange([]string{"HEAD", "HEAD"}, 1, true, decline) != CheckError {
		t.Fatal("cancellation did not stop the check")
	}
	if CmdCheckCommits("HEAD") != CheckFailed {
		t.Fatal("missing prefix and sign-off should be findings")
	}
	if checkCommits(2, []string{"HEAD", "invalid-object"}) != CheckError {
		t.Fatal("object read failure must take priority over findings")
	}
	if info, result := checkCommitLog("invalid-object", false, &emailAdvice{}); result != CheckError || info != (commitInfo{}) {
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
rev-list:--objects)
	if test -n "$TRACE_DIR"
	then
		cat >"$TRACE_DIR/prefetch"
		"$REAL_GIT" "$@" <"$TRACE_DIR/prefetch" >"$TRACE_DIR/objects" || exit 1
		exit 0
	fi
	echo '?missing'; exit 0 ;;
-c:fetch.negotiationAlgorithm=noop) exit 1 ;;
diff-tree:*)
	test "$FAIL_TREE" = yes && exit 1
	if test -n "$TRACE_DIR" && test "$2" = -r
	then
		echo "$6" >>"$TRACE_DIR/checked"
	fi ;;
esac
exec "$REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if CmdCheckCommits("invalid-ref") != CheckError || fetchBlobsInPartialClone([]string{"HEAD"}) == nil {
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
	for i := 0; i < 4; i++ {
		if err := exec.Command("git", "commit", "--allow-empty", "-s", "-m", "l10n: more").Run(); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command("git", "rev-list", "-5", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	ids := strings.Fields(string(out))
	for _, tc := range []struct {
		limit       int
		interactive bool
		answer      string
		count       int
		force       bool
	}{
		{1, false, "", 1, false},
		{1, true, "yes", 5, false},
		{5, true, "", 5, false},
		{1, true, "no", 0, false},
		{1, true, "", 1, true},
	} {
		dir := t.TempDir()
		setTestEnv(t, "TRACE_DIR", dir)
		ask := func(string, string) string {
			if tc.answer == "" {
				t.Fatal("unexpected prompt")
			}
			return tc.answer
		}
		result := func() CheckResult {
			if tc.force {
				const key = "check-commits--force"
				defer viper.Set(key, viper.Get(key))
				viper.Set(key, true)
			}
			return checkCommitRange(ids, tc.limit, tc.interactive, ask)
		}()
		if tc.count == 0 {
			if result != CheckError || CmdCheckCommits("HEAD..HEAD") != CheckPassed || Exist(filepath.Join(dir, "prefetch")) {
				t.Fatal("unexpected prefetch or cancellation result")
			}
			continue
		}
		want := strings.Join(ids[:tc.count], "\n") + "\n"
		for _, file := range []string{"prefetch", "checked", "objects"} {
			data, err := os.ReadFile(filepath.Join(dir, file))
			got := string(data)
			if file == "objects" {
				// rev-list --objects appends a path only to non-commit rows.
				got = ""
				for _, row := range strings.Split(string(data), "\n") {
					if row != "" && !strings.Contains(row, " ") {
						got += row + "\n"
					}
				}
			}
			if err != nil || got != want || result != CheckPassed {
				t.Fatalf("%+v %s: %q, want %q (%v, %v)", tc, file, data, want, err, result)
			}
		}
	}
}
