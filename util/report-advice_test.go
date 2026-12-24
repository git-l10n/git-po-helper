package util

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	log "github.com/sirupsen/logrus"
)

func adviceOutput(t *testing.T, run func()) string {
	t.Helper()
	return captureStream(t, &os.Stderr, run)
}

func reportStdout(t *testing.T, run func()) string {
	t.Helper()
	return captureStream(t, &os.Stdout, run)
}

func captureStream(t *testing.T, stream **os.File, run func()) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "output")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	old := *stream
	*stream = out
	defer func() { *stream = old; refreshReportColors() }()
	defer out.Close()
	run()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAdviceHistory(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.ErrorLevel)
	run := func(stop bool) {
		var history adviceHistory
		key := adviceKey{"verify", "openpgp", "fr.po"}
		report := func(message string, policy reportVisibility) {
			history.report(key, "test", log.WarnLevel, policy, "", []diagnostic{{Message: message}},
				[]diagnosticDetail{{"Fix", []string{"verify " + key.target}}},
				[]diagnosticDetail{{"Fix", []string{"retry"}}})
		}
		report("hidden", reportFiltered)
		report("", reportAlways)
		report("first", reportAlways)
		if stop {
			return
		}
		report("second", reportAlways)
		key.condition = "ssh"
		report("third", reportAlways)
		key.target = "de.po"
		report("fourth", reportAlways)
	}
	line := func(msg, fix string) string {
		return "⚠️ test\n    WARNING  " + msg + "\n             Fix: " + fix + "\n"
	}
	first := line("first", "verify fr.po")
	want := first + line("second", "retry") + line("third", "verify fr.po") + line("fourth", "verify de.po")
	if got := adviceOutput(t, func() { run(true); run(false) }); got != first+want {
		t.Fatalf("unexpected output after retry: %q", got)
	}
	got := adviceOutput(t, func() {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			reportBanner(log.InfoLevel, "Build pot template")
			reportResultMessages("", log.InfoLevel, "", []string{"Skipping checks"}, false)
		}()
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); run(true) }()
		}
		wg.Wait()
	})
	standalone := "ℹ️ Build pot template\n    INFO     Skipping checks\n"
	if strings.Count(got, first) != 4 || strings.ReplaceAll(got, first, "") != standalone {
		t.Fatalf("independent invocations: %q", got)
	}
}

func TestVisibleEmailAndGroupAdvice(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	run := func() {
		var a emailAdvice
		id := commitIdentity{"Alice <a@users.noreply.github.com>", "a@users.noreply.github.com", 0}
		groups := translationGroups{}
		for i, oid := range []string{"abc1234", "def5678", "1122334"} {
			log.SetLevel(log.ErrorLevel)
			if i == 0 {
				log.SetLevel(log.FatalLevel)
			}
			v := newCommitLog(oid)
			a.checkIdentities(&v, commitInfo{author: id, committer: id}, nil)
			groups.add("po/fr.po", id.raw, oid, 0)
			groups.add("po/de.po", id.raw, oid, 0)
		}
		log.SetLevel(log.WarnLevel)
		groups.report(30*86400, nil)
	}
	got := adviceOutput(t, run)
	for _, s := range []string{"commit def5678:", "commit 1122334:", "Possible cause:", "git config --show-origin",
		"Reason:", "- Atomic code", "- Translation updates", "- Keeping these", "- Git's localization"} {
		if strings.Count(got, s) != 1 {
			t.Fatalf("expected one %q in %s", s, got)
		}
	}
	if strings.Contains(got, "commit abc1234:") || strings.Count(got, "Fix: Amend") != 2 || adviceOutput(t, run) != got {
		t.Fatalf("wrong visibility or leaked state: %s", got)
	}
}
