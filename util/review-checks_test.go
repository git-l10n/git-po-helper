package util

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheckReviewEntriesHeaderlessContext(t *testing.T) {
	target := writeReviewCheckCatalogs(t, "", `msgctxt "menu"
msgid "File"
msgstr "Datei"
`)
	pot := filepath.Join(t.TempDir(), "git.pot")
	writeReviewCheckFile(t, pot, "msgid \"File\"\nmsgstr \"\"\n")
	checks, err := CheckReviewEntries(target, pot)
	if err != nil {
		t.Fatal(err)
	}
	context := "menu"
	want := []ReviewRisk{{Reason: ReviewRiskNonAuthoritative, MsgID: "File", MsgCtxt: &context, MsgStr: []string{"Datei"}}}
	if !reflect.DeepEqual(checks.Risks, want) {
		t.Fatalf("risks = %+v, want %+v", checks.Risks, want)
	}
}

func TestCheckReviewEntries(t *testing.T) {
	target := writeReviewCheckCatalogs(t, `msgid "changed"
msgstr "before"

msgid "unchanged"
msgstr "same"

msgid "deleted"
msgstr "before"

msgid "retired"
msgstr "before"

#~ msgid "old obsolete"
#~ msgstr "before"
`, `msgid ""
msgstr "Language: de\\n"

msgid "changed"
msgstr "after"

msgid "unchanged"
msgstr "same"

msgid "added"
msgstr ""

msgctxt "menu"
msgid "context"
msgstr "translation"

msgid "one"
msgid_plural "many"
msgstr[0] "first"
msgstr[1] "second"

msgid "allowed"
msgstr "translation"

#~ msgid "retired"
#~ msgstr "retired translation"

#~ msgid "old obsolete"
#~ msgstr "old translation changed"
`)
	pot := filepath.Join(t.TempDir(), "git.pot")
	writeReviewCheckFile(t, pot, `msgid ""
msgstr "Project-Id-Version: Git\\n"

msgid "allowed"
msgstr ""

msgctxt "button"
msgid "context"
msgstr ""

msgid "one"
msgid_plural "other"
msgstr[0] ""
msgstr[1] ""

#~ msgid "added"
#~ msgstr ""
`)
	checks, err := CheckReviewEntries(target, pot)
	if err != nil {
		t.Fatal(err)
	}
	if checks.Warning != "" {
		t.Fatal(checks.Warning)
	}
	context := "menu"
	want := []ReviewRisk{
		{Reason: ReviewRiskNonAuthoritative, MsgID: "added", MsgStr: []string{""}},
		{Reason: ReviewRiskNonAuthoritative, MsgID: "changed", MsgStr: []string{"after"}},
		{Reason: ReviewRiskNonAuthoritative, MsgID: "one", MsgIDPlural: "many", MsgStr: []string{"first", "second"}},
		{Reason: ReviewRiskNonAuthoritative, MsgID: "context", MsgCtxt: &context, MsgStr: []string{"translation"}},
		{Reason: ReviewRiskObsolete, MsgID: "retired", MsgStr: []string{"retired translation"}},
	}
	if !reflect.DeepEqual(checks.Risks, want) {
		t.Fatalf("risks = %#v, want %#v", checks.Risks, want)
	}
}

func TestCheckReviewEntriesUnavailablePOT(t *testing.T) {
	target := writeReviewCheckCatalogs(t, "", `msgid "added"
msgstr "translation"

#~ msgid "obsolete"
#~ msgstr "obsolete translation"
`)
	for _, tt := range []struct {
		name, contents, warning string
	}{
		{name: "missing", warning: "missing"},
		{name: "directory", warning: "read"},
		{name: "blank", contents: " \n", warning: "empty"},
		{name: "comments", contents: "# Comment\n", warning: "only comments"},
		{name: "invalid", contents: "msgid \"incomplete\"\n", warning: "parse"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pot := filepath.Join(t.TempDir(), "git.pot")
			switch tt.name {
			case "missing":
			case "directory":
				if err := os.Mkdir(pot, 0755); err != nil {
					t.Fatal(err)
				}
			default:
				writeReviewCheckFile(t, pot, tt.contents)
			}
			checks, err := CheckReviewEntries(target, pot)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(checks.Warning, tt.warning) || !strings.Contains(checks.Warning, "git.pot") {
				t.Fatalf("warning = %q, want reason %q and path", checks.Warning, tt.warning)
			}
			want := []ReviewRisk{{Reason: ReviewRiskObsolete, MsgID: "obsolete", MsgStr: []string{"obsolete translation"}}}
			if !reflect.DeepEqual(checks.Risks, want) {
				t.Fatalf("risks = %#v, want %#v", checks.Risks, want)
			}
		})
	}
}

func TestCheckReviewEntriesFoldedObsoleteWithoutHeader(t *testing.T) {
	target := writeReviewCheckCatalogs(t, "", `#~ msgid ""
#~ "part 1 "
#~ "part 2"
#~ msgstr "old text"
`)
	checks, err := CheckReviewEntries(target, filepath.Join(t.TempDir(), "git.pot"))
	if err != nil {
		t.Fatal(err)
	}
	want := []ReviewRisk{{Reason: ReviewRiskObsolete, MsgID: "part 1 part 2", MsgStr: []string{"old text"}}}
	if !reflect.DeepEqual(checks.Risks, want) {
		t.Fatalf("risks = %#v, want %#v", checks.Risks, want)
	}
}

func writeReviewCheckCatalogs(t *testing.T, old, new string) *CompareTarget {
	t.Helper()
	dir := t.TempDir()
	target := &CompareTarget{OldFile: filepath.Join(dir, "old.po"), NewFile: filepath.Join(dir, "new.po")}
	writeReviewCheckFile(t, target.OldFile, old)
	writeReviewCheckFile(t, target.NewFile, new)
	return target
}

func writeReviewCheckFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}
