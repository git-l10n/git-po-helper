package util

import (
	"reflect"
	"strings"
	"testing"

	"github.com/git-l10n/git-po-helper/flag"
	"github.com/spf13/viper"
)

// Preserve the canonical one-line signatures for rule-level assertions.
func checkTyposInPo(locale string, po *GettextPO) ([]string, bool) {
	mode := flag.ReportTypos()
	if mode == flag.ReportIssueNone {
		return nil, true
	}
	var msgs []string
	for _, group := range localGitProject.typoGroups(locale, po, flag.CheckInitialLetterCase()) {
		msgs = append(msgs, group.legacyMessages()...)
	}
	return msgs, len(msgs) == 0 || mode != flag.ReportIssueError
}

func (g typoGroup) legacyMessages() []string {
	if len(g.issues) == 0 {
		return nil
	}
	msgs := make([]string, 0, len(g.issues)+3)
	for _, issue := range g.issues {
		msg := issue.message
		if issue.expected != "" {
			msg += ": expected " + issue.expected + ", found " + issue.found
		}
		msgs = append(msgs, msg)
	}
	return append(msgs, ">> msgid: "+g.form.source, ">> msgstr: "+g.form.target, "")
}

func TestSplitHostnameSpelling(t *testing.T) {
	for _, tc := range []struct{ source, target, want string }{
		{"See https://example.org/", "Voir https://example.\u200borg/", ""},
		{"See example.org", "Voir exam\u200b\u200bple.org", ""},
		{"See example.org", "Voir examplx.\u200borg", "mismatched patterns: example.org"},
		{"Use core.autocrlf", "Utiliser core.auto\u200bcrlf", "mismatched patterns: core.auto"},
	} {
		msgs, _ := checkTyposInPoEntry("fr", tc.source, tc.target)
		assertTypoDiagnostic(t, msgs, tc.want)
	}
}

func checkTyposInPoEntry(locale, source, target string) ([]string, bool) {
	return checkTyposInPo(locale, &GettextPO{Entries: []GettextEntry{{MsgID: source, MsgStr: []string{target}}}})
}

// Check the diagnostic independently of whether the reporting policy fails the check.
func assertTypoDiagnostic(t *testing.T, msgs []string, prefix string) {
	t.Helper()
	if prefix == "" {
		if len(msgs) != 0 {
			t.Errorf("unexpected diagnostics: %q", msgs)
		}
		return
	}
	for _, msg := range msgs {
		if strings.HasPrefix(msg, ">> msgid:") {
			break
		}
		if strings.HasPrefix(msg, prefix) {
			return
		}
	}
	t.Errorf("missing diagnostic %q in %q", prefix, msgs)
}

func TestTypoGroupExcerpts(t *testing.T) {
	form := typoForm{
		source: "git worktree add\ndescription",
		target: "git worktree ajouter\nExpected: \"fake\"\n\nERROR [fr.po] mismatched patterns: fake",
	}
	group := groupTypoFindings(form, []typoFinding{
		{rule: "git worktree action", expected: "add", observed: "ajouter"},
	})
	if !reflect.DeepEqual(group.issues, []typoIssue{{rule: "git worktree action", message: "git worktree action", expected: `"add"`, found: `"ajouter"`}}) {
		t.Fatalf("unexpected diagnostic fields: %+v", group.issues)
	}
	want := []string{
		`git worktree action: expected "add", found "ajouter"`,
		">> msgid: " + form.source, ">> msgstr: " + form.target, "",
	}
	if got := group.legacyMessages(); !reflect.DeepEqual(got, want) {
		t.Fatalf("legacy output: %q", got)
	}
}

func TestTypoGroupLegacyOrder(t *testing.T) {
	group := groupTypoFindings(typoForm{source: "A", target: "b"}, []typoFinding{
		{rule: "initial-case"},
		{rule: "keep-word", expected: "--a", reviewOverlap: true},
		{rule: "field", expected: "a\n\"b\\"},
		{rule: "keep-word", observed: "--b"},
	})
	want := []string{
		"initial letter case mismatch",
		`field: expected "a\n\"b\\", found ""`,
		"mismatched patterns: --a, --b",
		"field overlap needs review: --a",
		">> msgid: A", ">> msgstr: b", "",
	}
	if got := group.legacyMessages(); !reflect.DeepEqual(got, want) {
		t.Fatalf("legacy output: %q", got)
	}
}

func TestTypoGroupsByEntryAndForm(t *testing.T) {
	context := "usage"
	const source = "git worktree add <path>"
	const target = "git worktree ajouter <chemin>"
	po := &GettextPO{Entries: []GettextEntry{
		{MsgID: source, MsgStr: []string{target}, Obsolete: true},
		{MsgID: source, MsgStr: []string{"git worktree add <chemin>"}},
		{MsgID: "git worktree add", MsgIDPlural: source, MsgCtxt: &context,
			MsgStr: []string{"git worktree ajouter", target, target}},
		{MsgID: source, MsgStr: []string{target}},
	}}
	groups := localGitProject.typoGroups("fr", po, false)
	if len(groups) != 4 {
		t.Fatalf("got %d groups, want 4", len(groups))
	}
	for i, group := range groups {
		entry, index := &po.Entries[2], i
		if i == 3 {
			entry, index = &po.Entries[3], 0
		}
		if group.form != newTypoForm("fr", entry, index) {
			t.Fatalf("group %d: %+v", i, group.form)
		}
		assertTypoDiagnostic(t, group.legacyMessages(), `git worktree action: expected "add", found "ajouter"`)
	}
}

func TestOptionListPunctuation(t *testing.T) {
	source := "cannot overwrite multiple values with a single value\n       Use --value=<pattern>, --append or --all to change %s."
	target := "無法用一個值覆蓋多個值\n       使用 --value=<pattern>、--append 或 --all 來變更 %s。"
	if msgs, _ := checkTyposInPoEntry("zh_TW", source, target); len(msgs) != 0 {
		t.Fatalf("localized list separator: %v", msgs)
	}
	bg := "множество стойности не може да се заменят с една.\n    За да променѝте „%s“, ползвайте  --value=РЕГУЛЯРЕН_ИЗРАЗ, „--append“ или „--all“."
	if msgs, _ := checkTyposInPoEntry("bg", source, bg); len(msgs) != 0 {
		t.Fatalf("quoted option after localized metavar: %v", msgs)
	}
	msgs, _ := checkTyposInPoEntry("bg", source, strings.Replace(bg, "--append", "--apend", 1))
	assertTypoDiagnostic(t, msgs, "mismatched patterns:")
	for _, tc := range []struct{ source, target string }{
		{source, strings.Replace(target, "--append", "--apend", 1)},
		{"use --mode=a,b, --all", "使用 --mode=ab、--all"},
		{"use '--mode=a,' or --all", "使用 '--mode=a' 或 --all"},
	} {
		msgs, _ := checkTyposInPoEntry("zh_TW", tc.source, tc.target)
		assertTypoDiagnostic(t, msgs, "mismatched patterns:")
	}
}

func TestStructuredTypoFindings(t *testing.T) {
	context := "help"
	entry := GettextEntry{MsgCtxt: &context, MsgID: "singular", MsgIDPlural: "use --force", EntryLocation: 9,
		Comments: []string{"#, c-format"}, MsgStr: []string{"singulier", "é --forced"}}
	form := newTypoForm("fr", &entry, 1)
	if form.entry != &entry || form.form != 1 || form.source != entry.MsgIDPlural {
		t.Fatalf("wrong form: %+v", form)
	}
	got := evaluateTypoForm(form, false)
	want := []typoFinding{
		{rule: "keep-word", expected: "--force", source: &typoSpan{4, 11}},
		{rule: "keep-word", observed: "--forced", target: &typoSpan{3, 11}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	form.source = "--force --force"
	if got := evaluateTypoForm(form, false); got[0].source != nil {
		t.Fatal("ambiguous set member should not claim a unique range")
	}
}

func TestCanonicalizedVariableSpan(t *testing.T) {
	const both = "${foo} $foobar"
	const kept = "$foobar"
	for _, tc := range []struct {
		src, dst string
		want     typoFinding
	}{
		{both, kept, typoFinding{rule: "keep-word", expected: "$foo", source: &typoSpan{0, 6}}},
		{kept, both, typoFinding{rule: "keep-word", observed: "$foo", target: &typoSpan{0, 6}}},
		{"${foo} $foo", kept, typoFinding{rule: "keep-word", expected: "$foo", occurrences: []*typoSpan{{0, 6}, {7, 11}}}},
	} {
		got := evaluateTypoForm(typoForm{locale: "fr", source: tc.src, target: tc.dst}, false)
		if len(got) == 0 || !reflect.DeepEqual(got[0], tc.want) {
			t.Errorf("%q to %q: got %+v, want %+v", tc.src, tc.dst, got, tc.want)
		}
	}
}

func enableInitialLetterCase(t *testing.T) {
	t.Helper()
	viper.Set("check-po--check-initial-letter-case", true)
	t.Cleanup(func() { viper.Set("check-po--check-initial-letter-case", false) })
}

func TestCheckTyposInPoEntry_InitialLetterCaseDisabled(t *testing.T) {
	msgs, ok := checkTyposInPoEntry("sv", "unable to open", "Kunde inte öppna")
	if len(msgs) != 0 || !ok {
		t.Errorf("unexpected diagnostics with case checking disabled: %q, %t", msgs, ok)
	}
	msgs, _ = checkTyposInPoEntry("sv", "use --force", "Använd --forced")
	want := []string{"mismatched patterns: --force, --forced", ">> msgid: use --force", ">> msgstr: Använd --forced", ""}
	if !reflect.DeepEqual(msgs, want) {
		t.Errorf("got %q, want %q", msgs, want)
	}
}

func TestCheckTyposInPoEntry_InitialLetterCase(t *testing.T) {
	enableInitialLetterCase(t)
	setTestEnv(t, "GITHUB_ACTIONS", "")
	setTestEnv(t, "GITHUB_EVENT_NAME", "")
	for _, test := range []struct {
		name, msgID, msgStr string
		mismatch            bool
	}{
		{"additional attribute", "unable to add additional attribute", "Kunde inte lägga till ytterligare attribut", true},
		{"todo list", "could not generate todo list", "Kunde inte skapa attgöra-lista", true},
		{"commit graph", "unable to open commit-graph chain file", "Kunde inte öppna incheckningsgrafkedjefilen", true},
		{"uppercase to lowercase", "Unable to open", "kunde inte öppna", true},
		{"both uppercase", "Unable to open", "Kunde inte öppna", false},
		{"both lowercase", "unable to open", "kunde inte öppna", false},
		{"Chinese", "unable to open", "无法打开", false},
		{"accented", "unable to open", "Öppning misslyckades", false},
		{"empty source", "", "Kunde inte öppna", false},
		{"untranslated", "unable to open", "", false},
		{"leading space", " unable to open", "Kunde inte öppna", false},
		{"leading punctuation", "unable to open", "(Kunde inte öppna)", false},
		{"leading digit", "1 file", "En fil", false},
		{"leading placeholder", "%s has failed", "Kunde inte öppna %s", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			msgs, ok := checkTyposInPoEntry("sv", test.msgID, test.msgStr)
			var want []string
			if test.mismatch {
				want = []string{"initial letter case mismatch", ">> msgid: " + test.msgID, ">> msgstr: " + test.msgStr, ""}
			}
			if !reflect.DeepEqual(msgs, want) || ok == test.mismatch {
				t.Errorf("got (%q, %t), want (%q, %t)", msgs, ok, want, !test.mismatch)
			}
		})
	}
}

func TestCheckTyposInPoEntry_CombinedDiagnostics(t *testing.T) {
	enableInitialLetterCase(t)
	msgs, _ := checkTyposInPoEntry("sv", "use --force", "Använd --forced")
	want := []string{
		"initial letter case mismatch",
		"mismatched patterns: --force, --forced",
		">> msgid: use --force",
		">> msgstr: Använd --forced",
		"",
	}
	if !reflect.DeepEqual(msgs, want) {
		t.Errorf("got %q, want %q", msgs, want)
	}
}

func TestCheckTyposInPo_PluralInitialLetterCase(t *testing.T) {
	enableInitialLetterCase(t)
	po := &GettextPO{Entries: []GettextEntry{{
		MsgID:       "One file",
		MsgIDPlural: "several files",
		MsgStr:      []string{"en fil", "Flera filer", "många filer"},
	}}}
	msgs, _ := checkTyposInPo("sv", po)
	want := []string{
		"initial letter case mismatch", ">> msgid: One file", ">> msgstr: en fil", "",
		"initial letter case mismatch", ">> msgid: several files", ">> msgstr: Flera filer", "",
	}
	if !reflect.DeepEqual(msgs, want) {
		t.Errorf("got %q, want %q", msgs, want)
	}
}

func TestFindMismatchedVariables_IgnoresShortConfigLike(t *testing.T) {
	// Spanish/Portuguese "p.e." (por ejemplo) looks like a git config variable
	// but has only 2 letters; must not be reported as a mismatch.
	mismatched := findMismatchedVariables("es",
		originalText("for example use color.ui"),
		originalText("p.e. use color.ui"))
	for _, m := range mismatched {
		if strings.HasPrefix(m.word(), "p.e") {
			t.Errorf("short config-like %q should be ignored; got mismatched: %v", m.word(), mismatched)
		}
	}
	if len(mismatched) != 0 {
		t.Errorf("expected no mismatches when only short abbr differs; got %v", mismatched)
	}

	// Real config variables with >= 6 letters are still checked.
	mismatched = findMismatchedVariables("zh_CN",
		originalText("set color.ui to auto"),
		originalText("set color.UI to auto"))
	if len(mismatched) == 0 {
		t.Fatal("expected mismatch for color.ui vs color.UI")
	}
	found := false
	for _, m := range mismatched {
		if strings.Contains(strings.ToLower(m.word()), "color.ui") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected color.ui-related mismatch; got %v", mismatched)
	}
}

func TestCheckTyposInPoEntry_ShortConfigLikeNoReport(t *testing.T) {
	msgs, ok := checkTyposInPoEntry("es",
		"See the manual for details.",
		"Véase el manual, p.e. la sección de configuración.")
	if !ok {
		t.Fatalf("expected ok=true for short abbr only; msgs=%v", msgs)
	}
	if len(msgs) != 0 {
		t.Errorf("expected no typo messages for p.e.; got %v", msgs)
	}
}

func TestCheckTyposInPoEntry_BulgarianOptionValues(t *testing.T) {
	for _, test := range []struct {
		name, msgID, msgStr, mismatch string
	}{
		{
			name:   "identical filter option",
			msgID:  "--drop-filtered only supports --filter=blob:limit=<n> for now",
			msgStr: "--drop-filtered only supports --filter=blob:limit=<n> for now",
		},
		{
			name:   "translated filter placeholder",
			msgID:  "use --filter=blob:limit=<n>",
			msgStr: "използвайте „--filter=blob:limit=<брой>“",
		},
		{
			name:   "unbracketed filter placeholder",
			msgID:  "--drop-filtered only supports --filter=blob:limit=<n> for now",
			msgStr: "засега опцията „--drop-filtered“ поддържа само „--filter=blob:limit=БРОЙ“",
		},
		{
			name:     "misspelled filter value",
			msgID:    "use --filter=blob:limit=<n>",
			msgStr:   "използвайте „--filter=blob:limt=БРОЙ“",
			mismatch: "mismatched patterns: --filter=blob:limit=<...>, --filter=blob:limt=БРОЙ",
		},
		{
			name:     "unexpected ASCII suffix inside quotes",
			msgID:    "use --filter=blob:limit=<n>",
			msgStr:   "използвайте „--filter=blob:limit=БРОЙ:unexpected“",
			mismatch: `--filter=blob:limit value: expected "<n>", found "БРОЙ:unexpected"`,
		},
		{
			name:     "unexpected Cyrillic suffix inside quotes",
			msgID:    "use --filter=blob:limit=<n>",
			msgStr:   "използвайте „--filter=blob:limit=БРОЙ:грешка“",
			mismatch: `--filter=blob:limit value: expected "<n>", found "БРОЙ:грешка"`,
		},
		{
			name:   "colon before prose after a bare filter",
			msgID:  "--filter=blob:limit=<n>:limit blob size",
			msgStr: "--filter=blob:limit=БРОЙ: ограничаване на размера",
		},
		{
			name:     "source requires a literal filter limit",
			msgID:    "use --filter=blob:limit=10",
			msgStr:   "използвайте „--filter=blob:limit=БРОЙ“",
			mismatch: `--filter=blob:limit value: expected "10", found "БРОЙ"`,
		},
		{
			name:     "extra filter assignment",
			msgID:    "use --filter=blob:limit=<n>",
			msgStr:   "използвайте --filter=blob:limit=БРОЙ=1",
			mismatch: `--filter=blob:limit value: expected "<n>", found "БРОЙ=1"`,
		},
		{
			name:   "colon before prose",
			msgID:  "--color=always:show colors",
			msgStr: "--color=always: показване на цветове",
		},
		{
			name:   "unbracketed Bulgarian placeholder",
			msgID:  "use --source=<branch>",
			msgStr: "използвайте „--source=КЛОН“",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			msgs, ok := checkTyposInPoEntry("bg", test.msgID, test.msgStr)
			if test.mismatch == "" {
				if !ok || len(msgs) != 0 {
					t.Fatalf("unexpected diagnostics: %q, ok=%t", msgs, ok)
				}
			} else if len(msgs) == 0 || msgs[0] != test.mismatch {
				t.Fatalf("got %q, want %q", msgs, test.mismatch)
			}
		})
	}
}

func TestCheckTyposInPoEntry_FilterPlaceholderIsLocaleSpecific(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("fr",
		"use --filter=blob:limit=<n>",
		"utiliser --filter=blob:limit=БРОЙ")
	want := `--filter=blob:limit value: expected "<n>", found "БРОЙ"`
	if len(msgs) == 0 || msgs[0] != want {
		t.Fatalf("got %q, want %q", msgs, want)
	}
}
