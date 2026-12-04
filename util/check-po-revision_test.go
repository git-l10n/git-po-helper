package util

import (
	"strings"
	"testing"
)

func TestRevisionFields(t *testing.T) {
	for _, tc := range []struct{ src, dst, expected, observed string }{
		{"Could not parse HEAD^{tree}", "无法解析 HEAD^{树}", "^{tree}", "^{树}"},
		{"Could not parse HEAD^{tree}", "解析 HEAD 失败", "^{tree}", ""},
		{"git reset HEAD^", "git reset HEAD~2", "^", "~2"},
		{"MERGE_HEAD exists", "MERGE_HEADS existe", "MERGE_HEAD", "MERGE_HEADS"},
		{"MERGE_HEAD exists", "FETCH_HEAD existe", "MERGE_HEAD", "FETCH_HEAD"},
		{"MERGE_HEAD exists", "existe", "MERGE_HEAD", ""},
		{"MERGE_HEAD exists", ".git/MERGE_HEAD existe", "", ""},
		{"The tree above HEAD", "L’arbre au-dessus de HEAD", "", ""},
		{"HEAD^{tree} and HEAD^{commit}", "HEAD^{commit} 和 HEAD^{tree}", "", ""},
		{"refs/heads/%s", "refs/tags/%s", "heads", "tags"},
		{"refs/remotes/<name>/HEAD", "refs/remotes/<nom>/TÊTE", "HEAD", "TÊTE"},
		{"delete refs/remotes/<name>/HEAD", "supprimer refs/remotes/<nom>", "HEAD", ""},
		{"delete refs/remotes/<name>/HEAD", "supprimer refs/remotes/<nom>/HEAD", "", ""},
		{"refs/remotes/<name>/HEAD", "refs/remotes/<nom>/%(refname)", "", ""},
		{"refs/remotes/<name>/HEAD", "refs/remotes/<a> ou refs/remotes/<b>", "", ""},
		{"refs/remotes/<name>/HEAD", "refs/remotes/ИМЕ/HEAD", "", ""},
		{"refs/heads/main", "refs/heads/main", "", ""},
		{"See myrefs/heads/foo and src/HEAD^{tree}", "Traduction libre", "", ""},
		{"MERGE_HEAD ORIG_HEAD", "FOO_HEAD BAR_HEAD", "", ""},
	} {
		form := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(form, revisionFields(form), nil)
		if tc.expected == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].expected != tc.expected || got[0].observed != tc.observed {
			t.Errorf("%q -> %q: %+v", tc.src, tc.dst, got)
		}
	}
}

func TestRemoteNamespaceLegacyCoverage(t *testing.T) {
	const source = "delete refs/remotes/<name>/HEAD"
	for _, tc := range []struct{ locale, remote string }{
		{"bg", "ИМЕ"}, {"fr", "<nom>"}, {"zh_CN", "<名称>"}, {"es", "<nombre>"},
	} {
		form := typoForm{locale: tc.locale, source: source, target: "delete refs/remotse/" + tc.remote + "/HEAD"}
		got := evaluateTypoForm(form, false, revisionFields)
		if len(got) != 1 || got[0].expected != "remotes" || got[0].observed != "remotse" {
			t.Errorf("%s: %+v", tc.locale, got)
		}
	}
	for _, dst := range []string{"refs/remotse/origin/HEAD", "refs/remotse/<nom>/main", "refs/remotse/<nom>/HEAD.extra"} {
		form := typoForm{locale: "fr", source: source, target: dst}
		found := false
		for _, f := range evaluateTypoForm(form, false, revisionFields) {
			found = found || f.rule == "keep-word"
		}
		if !found {
			t.Errorf("lost legacy diagnosis for %q", dst)
		}
	}
}

func TestDefaultRevisionCheck(t *testing.T) {
	const source = "Could not parse HEAD^{tree}"
	if msgs, ok := checkTyposInPoEntry("zh_TW", source, "無法解析 HEAD^{tree}"); !ok {
		t.Fatalf("valid translation: %v", msgs)
	}
	msgs, ok := checkTyposInPoEntry("zh_TW", source, "無法解析 HEAD^{arbre}")
	if ok || !strings.Contains(strings.Join(msgs, "\n"), `revision: expected "^{tree}", found "^{arbre}"`) {
		t.Fatalf("missed peel type substitution: %v", msgs)
	}
}

func TestRevisionLeavesIndependentLegacyErrors(t *testing.T) {
	for _, tc := range []struct{ src, dst string }{
		{"git restore --source=HEAD", "git checkout -f HEAD"},
		{"HEAD points outside of refs/heads/", "HEAD points outside of refs/heads"},
	} {
		form := typoForm{locale: "fr", source: tc.src, target: tc.dst}
		findings := evaluateTypoForm(form, false, revisionFields)
		if len(findings) == 0 {
			t.Fatal("missing legacy finding for " + tc.src)
		}
		for _, f := range findings {
			if f.rule != "keep-word" || f.reviewOverlap {
				t.Errorf("%s: unexpected finding %+v", tc.src, f)
			}
		}
	}
}
