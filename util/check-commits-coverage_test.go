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
		if err != nil || len(got) != 1 || got[0] != (treeChange{path, 'M'}) {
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

func TestPRRangeSelection(t *testing.T) {
	preparePoFilterTestRepo(t, "")
	defer viper.Set("github-action-event", viper.Get("github-action-event"))
	viper.Set("github-action-event", "pull_request_target")
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(out))
	full := head + ".." + head
	for _, revisions := range [][]string{nil, {"HEAD..HEAD"}, {"--all"}, {full, "HEAD"}, {head + "..." + head}} {
		if p, err := resolvePR(revisions, nil); p != nil || err != nil {
			t.Errorf("unexpected PR for %v: %v, %v", revisions, p, err)
		}
	}
	if p, err := resolvePR([]string{full}, []string{"po/"}); p != nil || err != nil {
		t.Fatalf("path-filtered PR: %v, %v", p, err)
	}
	p, err := resolvePR([]string{strings.ToUpper(full)}, nil)
	if err != nil || p == nil || p.mergeBase != head || p.head != head || p.base != head {
		t.Fatalf("full PR range: %v, %v", p, err)
	}
	for _, event := range []string{"push", "pull_request", "workflow"} {
		viper.Set("github-action-event", event)
		if p, err := resolvePR([]string{full}, nil); p != nil || err != nil {
			t.Errorf("unexpected PR for %s: %v, %v", event, p, err)
		}
	}
}
