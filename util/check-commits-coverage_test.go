package util

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestRawTreeChanges(t *testing.T) {
	for _, width := range []int{40, 64} {
		oid := strings.Repeat("a", width)
		header := ":100644 100755 " + oid + " " + oid + " "
		path := "po/a\t\n\xff.po"
		data := header + "M\x00" + path + "\x00"
		got, err := parseTreeChanges([]byte(data))
		if err != nil || len(got) != 1 || got[0] != (treeChange{path, 'M', "100644", "100755", oid, oid}) {
			t.Fatalf("%d-bit input: %v, %v", width*4, got, err)
		}
		for _, invalid := range []string{
			header + "R100\x00a\x00b\x00", header + "U\x00a\x00", header + "A\x00\x00",
			data[:len(data)-1], data + "incomplete", ":100644 100644 abc def M\x00a\x00",
		} {
			if _, err := parseTreeChanges([]byte(invalid)); err == nil {
				t.Errorf("accepted invalid diff %q", invalid)
			}
		}
	}
}

func TestResolveTwoDotRange(t *testing.T) {
	preparePoFilterTestRepo(t, "")
	cmd := exec.Command("git", "commit", "--allow-empty", "-m", "l10n: update")
	cmd.Env = gitTestEnv()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for _, rev := range []string{"..", "HEAD~...HEAD", "--grep=a..b", "HEAD^{/l10n..update}", "HEAD^{/l10n..update}^!", ":/l10n..update"} {
		if p, err := resolveTwoDotRange(rev); p != nil || err != nil {
			t.Errorf("unexpected range for %q: %v, %v", rev, p, err)
		}
	}
	want, err := resolveTwoDotRange("HEAD~..HEAD")
	if err != nil || want == nil || want.base == want.head {
		t.Fatalf("cannot resolve test range: %v, %v", want, err)
	}
	for _, rev := range []string{"HEAD~..", "HEAD^{/init}..HEAD", ":/init..HEAD", "HEAD~..:/update", "HEAD~..HEAD^{/l10n..update}"} {
		p, err := resolveTwoDotRange(rev)
		if err != nil || p == nil || p.base != want.base || p.head != want.head {
			t.Errorf("range %q: got %v, %v, want %v", rev, p, err, want)
		}
	}
	for _, rev := range []string{"HEAD..:/missing", "HEAD..HEAD^{tree}", "HEAD..HEAD:po/test.po"} {
		if p, err := resolveTwoDotRange(rev); err == nil || p != nil {
			t.Errorf("accepted invalid range %q: %v", rev, p)
		}
	}
}

func TestPRRangeSelection(t *testing.T) {
	preparePoFilterTestRepo(t, "")
	defer viper.Set("github-action-event", viper.Get("github-action-event"))
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(out))
	full := head + ".." + head
	for _, revisions := range [][]string{nil, {"HEAD"}, {"--all"}, {full, "HEAD"}, {head + "..." + head}} {
		if p, err := resolvePR(revisions, nil); p != nil || err != nil {
			t.Errorf("unexpected range for %v: %v, %v", revisions, p, err)
		}
	}
	if p, err := resolvePR([]string{full}, []string{"po/"}); p != nil || err != nil {
		t.Fatalf("path-filtered range: %v, %v", p, err)
	}
	p, err := resolvePR([]string{strings.ToUpper(full)}, nil)
	if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
		t.Fatalf("full range: %v, %v", p, err)
	}
	p, err = resolvePR([]string{"HEAD..HEAD"}, nil)
	if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
		t.Fatalf("abbreviated range: %v, %v", p, err)
	}
	short := head[:8] + ".." + head[:8]
	p, err = resolvePR([]string{short}, nil)
	if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
		t.Fatalf("short OID range: %v, %v", p, err)
	}
	if err := exec.Command("git", "branch", "-M", "main").Run(); err != nil {
		t.Fatal(err)
	}
	p, err = resolvePR([]string{"main..HEAD"}, nil)
	if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
		t.Fatalf("branch range: %v, %v", p, err)
	}
	tag := exec.Command("git", "-c", "user.name=T", "-c", "user.email=t@t.com", "tag", "-a", "-m", "annotated", "v1")
	if err := tag.Run(); err != nil {
		t.Fatal(err)
	}
	p, err = resolvePR([]string{"v1..HEAD"}, nil)
	if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
		t.Fatalf("annotated tag range: %v, %v", p, err)
	}
	for _, event := range []string{"", "push", "pull_request", "pull_request_target", "workflow"} {
		viper.Set("github-action-event", event)
		p, err := resolvePR([]string{full}, nil)
		if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
			t.Errorf("full range for %q: %v, %v", event, p, err)
		}
	}
	zero := strings.Repeat("0", len(head)) + ".." + head
	if p, err := resolvePR([]string{zero}, nil); p != nil || err != nil {
		t.Errorf("zero-base range: %v, %v", p, err)
	}
	if p, err := resolvePR([]string{"missing.." + head}, nil); err == nil || p != nil {
		t.Errorf("missing base: %v, %v", p, err)
	}
}
