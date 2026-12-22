package util

import (
	"strings"
	"testing"
)

func TestTreeRules(t *testing.T) {
	for _, tt := range []struct {
		path       string
		status     byte
		mode, rule string
	}{
		{"po/fr.po", 'A', "100644", ""},
		{"po/zh_CN.po", 'M', "100644", ""},
		{"po/pt_PT.po", 'D', "000000", treeReview},
		{"po/fr_.po", 'A', "100644", ""},
		{"po/zh_cn.po", 'A', "100644", ""},
		{"po/FR.po", 'A', "100644", ""},
		{"po//fr.po", 'A', "100644", treeReview},
		{"po/x/fr.po", 'A', "100644", treeReview},
		{"po/a b.po", 'A', "100644", ""},
		{"builtin/add.c", 'M', "100644", treeDenied},
		{"Makefile", 'D', "000000", treeDenied},
		{".github/workflows/l10n.yaml", 'A', "100644", treeDenied},
		{"po/fr.po\n", 'A', "100644", treeDenied},
		{"po/\xff.po", 'A', "100644", treeDenied},
		{"po/fr.pot", 'A', "100644", treeReview},
		{"po/TEAMS", 'M', "100644", ""},
		{"po/TEAMS", 'D', "000000", treeDenied},
		{"po/.gitattributes", 'D', "000000", treeDenied},
		{"po/.gitattributes", 'M', "100644", treeReview},
		{"po/.gitignore", 'D', "000000", treeReview},
		{"po/AGENTS.md", 'A', "100644", treeReview},
		{"po/README.md", 'M', "100644", treeReview},
		{"po/meson.build", 'M', "100644", treeReview},
		{l10nWorkflow, 'D', "000000", treeReview},
		{"po/fr.po", 'T', "100644", treeMode},
		{"po/fr.po", 'M', "100755", treeMode},
		{"po/fr.po", 'A', "120000", treeMode},
		{"po/fr.po", 'A', "160000", treeMode},
	} {
		c := treeChange{path: tt.path, status: tt.status, oldMode: "100644", newMode: tt.mode}
		if got, _ := treeRule(c); got != tt.rule {
			t.Errorf("%+v: got %q want %q", c, got, tt.rule)
		}
	}
}

func TestTreeChangeModes(t *testing.T) {
	for _, width := range []int{40, 64} {
		zero := strings.Repeat("0", width)
		id := strings.Repeat("a", width)
		for _, record := range []string{
			":000000 100644 " + zero + " " + id + " A",
			":100644 000000 " + id + " " + zero + " D",
			":120000 100644 " + id + " " + id + " T",
		} {
			changes, err := parseTreeChanges([]byte(record + "\x00po/fr.po\x00"))
			if err != nil || len(changes) != 1 || changes[0].status != record[len(record)-1] {
				t.Errorf("%s: %v %v", record, changes, err)
			}
		}
		for _, record := range []string{
			":000000 100644 " + id + " " + id + " A",
			":100644 100644 " + id + " " + zero + " D",
			":100644 100644 " + zero + " " + id + " M",
			":100644 100644 " + id + " " + zero + " T",
		} {
			if _, err := parseTreeChanges([]byte(record + "\x00po/fr.po\x00")); err == nil {
				t.Errorf("accepted %s", record)
			}
		}
	}
}
