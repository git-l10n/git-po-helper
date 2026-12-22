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

func TestCommitMailmap(t *testing.T) {
	bin := t.TempDir()
	setTestEnv(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	trace := filepath.Join(bin, "contacts")
	setTestEnv(t, "MAILMAP_TRACE", trace)
	const script = `#!/bin/sh
test "$1" = log || exit 1
echo batch >>"$MAILMAP_TRACE"
cat >>"$MAILMAP_TRACE"
printf 'second\000Alice <alice@example.org>\000Other <other@example.org>\n'
oid=first
case "$MAP_STATUS" in
fail) exit 1 ;;
short) exit 0 ;;
duplicate) oid=second ;;
unexpected) oid=third ;;
malformed) echo broken; exit 0 ;;
truncated) printf 'first\000Alice <alice@example.org>\000Alice\n'; exit 0 ;;
empty-author) printf 'first\000 <>\000Alice <alice@example.org>\n'; exit 0 ;;
empty-committer) printf 'first\000Alice <alice@example.org>\000broken<>\n'; exit 0 ;;
esac
printf '%s\000Alice <alice@example.org>\000Alice <alice@example.org>\n' "$oid"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	const alice = "Alice <alice@example.org>"
	commits := []string{"first", "second"}
	setTestEnv(t, "MAP_STATUS", "ok")
	m, err := mapCommitRange(commits)
	if err != nil || len(m) != 2 || *m["first"] != (mappedIdentities{alice, alice}) ||
		*m["second"] != (mappedIdentities{alice, "Other <other@example.org>"}) {
		t.Fatalf("unexpected identity mapping: %v, %v", m, err)
	}
	const want = "batch\nfirst\nsecond\n"
	if got, err := os.ReadFile(trace); err != nil || string(got) != want {
		t.Fatalf("unexpected mailmap lookups %q, err %v", got, err)
	}
	for _, status := range []string{
		"fail", "short", "duplicate", "unexpected", "malformed", "truncated",
		"empty-author", "empty-committer",
	} {
		setTestEnv(t, "MAP_STATUS", status)
		if m, err := mapCommitRange(commits); m != nil || err == nil {
			t.Errorf("%s: expected entire batch to be discarded, got %v, %v", status, m, err)
		}
	}
}

func TestCommitPathSelection(t *testing.T) {
	preparePoFilterTestRepo(t, potCheckPOHeader("msgid \"a\"\nmsgstr \"b\"\n"))
	defer viper.Set("pot-file", viper.Get("pot-file"))
	viper.Set("pot-file", "no")
	revisions := []string{"HEAD"}
	// The fixture has a failing root commit touching po/test.po.
	if got := CmdCheckCommits(revisions, []string{"HEAD", "--force", "--"}); got != CheckPassed {
		t.Fatalf("paths matching a revision, option or separator selected a commit: %v", got)
	}
	if got := CmdCheckCommits(revisions, []string{"--", "po/test.po"}); got != CheckFailed {
		t.Fatalf("matching path after a literal -- did not select the commit: %v", got)
	}
}

func TestCommitResults(t *testing.T) {
	preparePoFilterTestRepo(t, potCheckPOHeader("msgid \"a\"\nmsgstr \"b\"\n"))
	defer viper.Set("pot-file", viper.Get("pot-file"))
	viper.Set("pot-file", "no")
	if CmdCheckCommits([]string{"HEAD..HEAD"}, nil) != CheckPassed {
		t.Fatal("empty range failed")
	}
	decline := func(string, string) string { return "no" }
	if (&checkSession{}).checkCommitRange([]string{"HEAD", "HEAD"}, 1, true, decline, 30*86400, nil) != CheckError {
		t.Fatal("cancellation did not stop the check")
	}
	if CmdCheckCommits([]string{"HEAD"}, nil) != CheckFailed {
		t.Fatal("missing prefix and sign-off should be findings")
	}
	if (&checkSession{}).checkCommits(2, []string{"HEAD", "invalid-object"}, 30*86400, nil) != CheckError {
		t.Fatal("object read failure must take priority over findings")
	}
	if entry, ok := readCommitLog("invalid-object"); ok || entry != nil {
		t.Fatal("unreadable commit log")
	}
	setTestEnv(t, "MAX_COMMITS", "0")
	if CmdCheckCommits([]string{"HEAD"}, nil) != CheckError {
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
		(while test "$#" -gt 2; do shift; done; echo "$1") >>"$TRACE_DIR/checked"
	fi ;;
esac
exec "$REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if CmdCheckCommits([]string{"invalid-ref"}, nil) != CheckError || fetchBlobsInPartialClone([]string{"HEAD"}) == nil {
		t.Fatal("expected enumeration and prefetch failures")
	}
	for _, fail := range []string{"no", "yes", "no"} {
		setTestEnv(t, "FAIL_TREE", fail)
		want := CheckPassed
		if fail == "yes" {
			want = CheckError
		}
		if CmdCheckCommits([]string{"HEAD^..HEAD"}, nil) != want {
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
			return (&checkSession{}).checkCommitRange(ids, tc.limit, tc.interactive, ask, 30*86400, nil)
		}()
		if tc.count == 0 {
			if result != CheckError || CmdCheckCommits([]string{"HEAD..HEAD"}, nil) != CheckPassed || Exist(filepath.Join(dir, "prefetch")) {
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
