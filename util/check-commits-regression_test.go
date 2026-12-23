package util

import (
	"os"
	"testing"
)

func TestPlanRegressions(t *testing.T) {
	p := prCoverage{mergeBase: "M", head: "H", session: &checkSession{}, edits: map[string]int{"po/fr.po": 3}, finalPathsKnown: true, final: []treeChange{
		{path: "po/fr.po", oldMode: "100644", newMode: "100644", oldOID: "old", newOID: "new", status: 'M'},
		{path: "po/de.po", newMode: "100644", newOID: "new", status: 'A'},
		{path: "po/it.po", oldMode: "100644", oldOID: "old", status: 'D'},
		{path: "po/xx.po", oldMode: "100755", newMode: "100644", oldOID: "old", newOID: "old", status: 'M'},
	}}
	if p.session.regressionsEnabled() {
		t.Fatal("generic policy")
	}
	p.session.git = &ProjectPotConfig{effectiveAction: DefaultPotActionNo}
	if p.session.regressionsEnabled() {
		t.Fatal("disabled template")
	}
	p.session.git.effectiveAction = DefaultPotActionDownload
	if !p.session.regressionsEnabled() {
		t.Fatal("enabled template")
	}
	jobs := p.planRegressions()
	if len(jobs) != 2 || jobs["po/fr.po"].oldOID != "old" || jobs["po/fr.po"].edits != 3 || jobs["po/de.po"].oldOID != "" {
		t.Fatal(jobs)
	}
	p.finalPathsKnown = false
	if p.planRegressions() != nil {
		t.Fatal("unknown final diff")
	}
	p.finalPathsKnown, p.edits = true, nil
	if p.planRegressions() != nil {
		t.Fatal("disabled comparisons")
	}
}

func TestMissingBaselineObject(t *testing.T) {
	c := regressionCatalog(t, `msgid "x"
msgstr "y"
`)
	raw, _ := decodePoCatalog("", "", []byte("msgid \"x\"\nmsgstr \"y\"\n"))
	task := regressionTask{oldOID: "missing", baselineErr: os.ErrNotExist}
	if got := task.compare(&templateSnapshot{messages: c.index}, c.index, raw); got != CheckError || task.delta.after.states[translationComplete] != 1 || task.delta.unavailable == "" {
		t.Fatal(got, task.delta)
	}
	task.baselineErr = errPoContent
	if got := task.compare(&templateSnapshot{messages: c.index}, c.index, raw); got != CheckPassed || task.delta.unavailable == "" {
		t.Fatal(got, task.delta)
	}
}
