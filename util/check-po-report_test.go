package util

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func assertPoFiles(t *testing.T, inv *CheckInvocation, want ...poFileResult) {
	t.Helper()
	if inv.poReport == nil || len(inv.poReport.files) != len(want) {
		t.Fatalf("report %+v, want files %+v", inv.poReport, want)
	}
	for i, file := range inv.poReport.files {
		if file.path != want[i].path || file.pot != want[i].pot || file.result != want[i].result {
			t.Errorf("file %d: %+v, want %+v", i, file, want[i])
		}
	}
}

func TestCheckPoReportFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	for key, value := range map[string]any{"pot-file": "no", "check--no-check-filter": true} {
		defer viper.Set(key, viper.Get(key))
		viper.Set(key, value)
	}
	if err := os.Mkdir("po", 0700); err != nil {
		t.Fatal(err)
	}
	const clean = "msgid \"hello\"\nmsgstr \"bonjour\"\n"
	const marked = "msgid \"hello\"\nmsgstr \"\u202eBonjour\u202c\"\n\nmsgid \"hi\"\nmsgstr \"\u202eSalut\u202c\"\n"
	writeReviewCheckFile(t, "fr.po", gitCatalogFixture("fr.po", clean))
	writeReviewCheckFile(t, "po/fr.po", gitCatalogFixture("fr.po", marked))
	writeReviewCheckFile(t, "git.pot", potCheckPOHeader("msgid \"hello\"\nmsgstr \"\"\n"))
	inv := new(CheckInvocation)
	var result CheckResult
	output := adviceOutput(t, func() {
		result = inv.CheckPo("auto", "no", "po/fr.po", "po", "fr.po", "fr.po")
	})
	if result != CheckFailed || strings.Count(output, "directional override") != 2 {
		t.Fatalf("deferred Unicode result %v: %s", result, output)
	}
	assertPoFiles(t, inv, poFileResult{path: "po/fr.po", result: CheckFailed}, poFileResult{path: "fr.po"})

	// With a fixed template, the PO uses a trusted session. An independent
	// POT still runs its own checks and lacks Documentation/config here.
	if got := inv.CheckPo("auto", "git.pot", "git.pot", "fr.po"); got != CheckError {
		t.Fatalf("standalone POT result %v", got)
	}
	assertPoFiles(t, inv, poFileResult{path: "fr.po"}, poFileResult{path: "git.pot", pot: true, result: CheckError})
	if got := inv.CheckPo("auto", "git.pot", "fr.po"); got != CheckPassed {
		t.Fatalf("fixed template result %v", got)
	}
	assertPoFiles(t, inv, poFileResult{path: "fr.po"})
	if got := inv.CheckPo("auto", "no"); got != CheckError || inv.poReport != nil {
		t.Fatalf("empty call returned %v, report %+v", got, inv.poReport)
	}
}
