package util

import (
	"strings"
	"testing"
)

func TestGitLocale(t *testing.T) {
	const mismatch, review = "header.locale-mismatch", "header.locale-review"
	for _, tc := range []struct {
		name, language, canonical, rule string
		state                           localeState
	}{
		{"pt_PT", "pt-PT", "pt_PT", "", localeComparable},
		{"pt_PT", "PT-pt", "pt_PT", "", localeComparable},
		{"zh_Hans", "zh-Hans", "zh_Hans", "", localeComparable},
		{"pt_PT", "pt", "pt", mismatch, localeComparable}, // historical pt_PT.po
		{"pt_BR", "pt_PT", "pt_PT", mismatch, localeComparable},
		{"zh_CN", "zh", "zh", mismatch, localeComparable},
		{"zh_CN", "zh_TW", "zh_TW", mismatch, localeComparable},
		{"fr", "fr_FR", "fr_FR", mismatch, localeComparable},
		{"fr", "de.UTF-8", "de.UTF-8", mismatch, localeComparable},
		{"pt_PT", "pt_BR@custom", "pt_BR@custom", mismatch, localeComparable},
		{"zh_CN", "zh_TW.UTF-8", "zh_TW.UTF-8", mismatch, localeComparable},
		{"fr", "fr.UTF-8", "fr.UTF-8", review, localeReview},
		{"fr", "fr-x-test", "fr-x-test", review, localeReview},
		{"de", "de-1996", "de-1996", review, localeReview},
		{"fr", "de-1996", "de-1996", mismatch, localeComparable},
		{"fr", "fr-u-ca-gregory", "fr-u-ca-gregory", review, localeReview},
		{"de", "fr-u-ca-gregory", "fr-u-ca-gregory", mismatch, localeComparable},
		{"fr", "fr-a-ab-u-ca-x-z", "fr-a-ab-u-ca-x-z", review, localeReview},
		{"fr", "fr-u", "", "header.language", localeInvalid},
		{"fr", "fr-u-ca-U-nu", "", "header.language", localeInvalid},
		{"pt_PT", "PT-pt@custom", "pt_PT@custom", review, localeReview},
		{"fr", "???", "", "header.language", localeInvalid},
		{"fr", "fr@?", "", "header.language", localeInvalid},
		{"fr", "   ", "", "header.language", localeInvalid},
		{"fr.po", "fr", "", "header.filename", localeInvalid},
		{"PT_pt", "pt", "", "header.filename", localeInvalid},
	} {
		h := &headerEvidence{origin: headerOriginal, fields: []headerDeclaration{{"language", tc.language, 3, 4}}}
		got, issues := checkGitLocale("po/"+tc.name+".po", h)
		if got.expected != tc.name || got.state != tc.state || got.canonical != tc.canonical ||
			tc.rule != "header.filename" && got.raw != strings.TrimSpace(tc.language) {
			t.Errorf("%+v: got %+v", tc, got)
		}
		if tc.rule == "" && len(issues) == 0 {
			continue
		}
		if len(issues) != 1 || issues[0].rule != tc.rule || (issues[0].status() == CheckPassed) != (tc.rule == review) {
			t.Errorf("%+v: issues %+v", tc, issues)
			continue
		}
		i := issues[0]
		if (tc.rule == mismatch || tc.rule == review) && (i.first != 3 || i.last != 4 ||
			!strings.Contains(i.message, tc.language) || !strings.Contains(i.message, tc.name)) {
			t.Errorf("%+v: incomplete issue %+v", tc, i)
		}
	}
}

func TestGitLocaleDeclarations(t *testing.T) {
	for _, tc := range []struct{ extra, rule string }{
		{"", "header.language"},
		{`Language: pt\n`, "header.locale-mismatch"},
		{`Language: pt\nlanguage: pt\n`, "header.duplicate"},
	} {
		entries, err := decodePoCatalog("po/pt_PT.po", "", []byte(`msgid ""
msgstr "Project-Id-Version: Gitk\n`+tc.extra+`"`))
		if err != nil {
			t.Fatal(err)
		}
		h, issues := localGitProject.declarations(entries, false)
		got, more := checkGitLocale("po/pt_PT.po", h)
		issues = append(issues, more...)
		if got.expected != "pt_PT" || len(issues) != 2 || issues[0].rule != "header.project" || issues[1].rule != tc.rule {
			t.Errorf("%+v: %+v, %+v", tc, got, issues)
		}
	}
}
