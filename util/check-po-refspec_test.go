package util

import (
	"strings"
	"testing"
)

func TestDefaultRefspecCheck(t *testing.T) {
	po := &GettextPO{Entries: []GettextEntry{{
		Comments: []string{"#, c-format"},
		MsgID:    "use git push %s HEAD:%s",
		MsgStr:   []string{"utilisez git push %1$s HEAD:%2$s"},
	}}}
	if msgs, ok := checkTyposInPo("fr", po); !ok {
		t.Fatalf("valid push mapping: %v", msgs)
	}
	po.Entries[0].MsgStr[0] = "utilisez git push %1$s HEAD%2$s"
	msgs, ok := checkTyposInPo("fr", po)
	if ok || !strings.Contains(strings.Join(msgs, "\n"), `refspec: expected ":", found ""`) {
		t.Fatalf("missed deleted colon: %v", msgs)
	}
}

func TestRefspecFields(t *testing.T) {
	for _, tc := range []struct {
		src, dst string
		broken   bool
	}{
		{"git push %s HEAD:%s", "git push %s HEAD%s", true},
		{"git push %s HEAD:%s", "git push %1$s HEAD%2$s", true},
		{"git push %s HEAD:%s", "git push %1$s HEAD:%2$s", false},
		{"git push %s HEAD:%s", "git push %2$s HEAD%1$s", false},
		{"%d: git push %s HEAD:%s", "%1$d: git push %2$s HEAD%3$s", true},
		{"git push %s HEAD:<name-of-remote-branch>", "git push %s HEAD <branche>", true},
		{"git push %s HEAD:<name-of-remote-branch>", "git push %s HEAD:ИМЕ_НА_КЛОН", false},
		{"git push %s HEAD:<branch>", "git push %s HEAD:<远程分支>", false},
		{"try '%s:refs/heads/%s'", "使用 '%srefs/heads/%s'", true},
		{"'+refs/heads/*:refs/remotes/*'", "'+refs/heads/*refs/remotes/*'", true},
		{"git fetch repo HEAD:<branch>", "git fetch repo HEADbranch", false},
		{"<rev>:<path>", "<rev><chemin>", false},
		{"git push r HEAD:%s or git push r HEAD:%s", "git push r HEAD:%2$s ou git push r HEAD%1$s", true},
		{"git push r HEAD:%s or git push r HEAD:%s", "git push r HEAD:%2$s ou git push r HEAD:%1$s", false},
		{"try '%s:refs/heads/%s'", "essayer '%1$srefs/heads/%2$s'", true},
		{"HEAD: the branch", "HEAD la branche", false},
		{"git push r HEAD:%s or git push r HEAD:<name>", "git push r HEAD:<name> 或 git push r HEAD%s", true},
		{"git push r HEAD:<a> or git push r HEAD:<b>", "git push r HEAD<x> 或 git push r HEAD<y>", false},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, refspecFields(form), nil)
		if len(got) == 0 && !tc.broken {
			continue
		}
		if !tc.broken || len(got) != 1 || got[0].expected != ":" {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}

func TestRefspecQualifiedAttribution(t *testing.T) {
	form := typoForm{locale: "fr", source: "'%s:refs/heads/%s'", target: "'%srefs/heads/%s'"}
	var colon, namespace bool
	findings := evaluateTypoForm(form, false, refspecFields)
	for _, finding := range findings {
		switch finding.rule {
		case "refspec":
			colon = finding.expected == ":"
		case "keep-word":
			namespace = finding.expected == "refs/heads/"
		}
	}
	if !colon || !namespace {
		t.Fatalf("expected separate separator and legacy namespace diagnostics: %+v", findings)
	}
}
