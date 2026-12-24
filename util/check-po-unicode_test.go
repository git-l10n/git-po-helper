package util

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func unicodeFindings(t *testing.T, locale, data string, snap *templateSnapshot, base, head *translationCatalog) []FormatFinding {
	t.Helper()
	path := "po/" + locale + ".po"
	entries, _ := decodePoCatalog(path, "", []byte(data))
	var out FormatFindings
	fields := collectControls(catalogRevision{"", path}, []byte(data), entries, true, &out)
	reviewUnicode(fields, snap, base, head, &out)
	return out.Ordered()
}

func TestUnicodePositions(t *testing.T) {
	const prefix = "#, fuzzy\r\nmsgid \"x\" msgstr "
	for _, tc := range []struct {
		body, needle, code string
		first, last        int
	}{
		{`"中\033[31m"`, `\033`, "001B", 2, 2},
		{`"中\x1b[31m"`, `\x1b`, "001B", 2, 2},
		{"\"中\x1b\"", "\x1b", "001B", 2, 2},
		{`"a\000b" "c"`, `\000`, "0000", 2, 2},
		{"\"a\x00b\"", "\x00", "0000", 2, 2},
		{"\"a\\0\\\r\n33\"", "\\0", "001B", 2, 3},
		{"\"a\"\r\n\"\\342\"\r\n\"\\200\\256\"", "\\342", "202E", 3, 4},
		{"\"a\"\r\n\"\\r\"", "\\r", "000D", 3, 3},
		{`"a\302\233"`, `\302`, "009B", 2, 2},
		{`"a\177"`, `\177`, "007F", 2, 2},
	} {
		data := prefix + tc.body
		got := unicodeFindings(t, "fr", data, nil, nil, nil)
		want := fmt.Sprintf("U+%s@%d", tc.code, strings.Index(data, tc.needle))
		if len(got) != 1 || got[0].Actual != want || got[0].SourceField != "msgstr" || got[0].Occurrence != 2 || got[0].FirstLine != tc.first || got[0].LastLine != tc.last || got[0].Level != log.ErrorLevel {
			t.Errorf("%q: want %s, got %+v", tc.body, want, got)
		}
	}
	entries, err := decodePoCatalog("fr.po", "", []byte(prefix+`"a\000b" "c"`))
	if err != nil || entries[0].Fields[1].Value != "ac" {
		t.Fatalf("gettext truncation: %+v, %v", entries, err)
	}
}

func TestUnicodeGettext(t *testing.T) {
	data := `msgid ""
msgstr "Content-Type: text/plain; charset=UTF-8\n"

msgid "example"
msgstr "中\033[31m\\033"
"\342"
"\200\256"
`
	entries, err := decodePoCatalog("fr.po", "", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("msgfmt", "-o", "-", "-")
	cmd.Stdin = strings.NewReader(data)
	mo, err := cmd.Output()
	value := entries[1].Fields[1].Value
	if err != nil || value != "中\x1b[31m\\033\u202e" || !bytes.Contains(mo, []byte("\x00"+value+"\x00")) {
		t.Fatalf("msgfmt: %v, decoded=%q, MO=%q", err, value, mo)
	}
}

func TestUnicodeLayout(t *testing.T) {
	for _, tc := range []struct{ locale, value string }{
		{"zh_CN", `中文，标点。\\033\t\n�`},
		{"ar", "مثال \u2066git\u2069"},
		{"fa", "می\u200cروم"},
	} {
		data := fmt.Sprintf("msgid \"x\"\nmsgstr \"%s\"\n#~ msgid \"old\"\n#~ msgstr \"\\033\"", tc.value)
		if got := unicodeFindings(t, tc.locale, data, nil, nil, nil); len(got) != 0 {
			t.Errorf("%s: %+v", tc.locale, got)
		}
	}
	for _, data := range []string{"\ufeffmsgid \"x\"\nmsgstr \"y\"", "msgid \"x\"\nmsgstr \"a\ufeffb\""} {
		if got := unicodeFindings(t, "fr", data, nil, nil, nil); len(got) != 1 || got[0].Level != log.WarnLevel {
			t.Errorf("BOM: %+v", got)
		}
	}
	got := unicodeFindings(t, "fr", "msgid \"\"\nmsgstr \"X: \\033\\n\"\nmsgid \"a\"\nmsgid_plural \"b\"\nmsgstr[0] \"\u2066\"\nmsgstr[1] \"\u2069\"", nil, nil, nil)
	if len(got) != 3 || got[0].SourceField != "Header msgstr" || got[1].Rule != bidiRule || got[2].Rule != bidiRule || got[2].Form != 1 {
		t.Errorf("forms: %+v", got)
	}
}

func TestUnicodeBidi(t *testing.T) {
	for _, tc := range []struct {
		value  string
		errors int
	}{
		{"\u202a\u2066\u202eabc\u202c\u2069\u202c", 0},
		{"\u202a\u2066\u202c\u2069\u202c", 1},
		{"\u2067\u202eabc\u2069", 1},
		{"\u2066abc\n\u2069", 2},
		{"\u202c\u2069", 2},
		{strings.Repeat("\u2068", maxBidiDepth) + strings.Repeat("\u2069", maxBidiDepth), 0},
	} {
		n := 0
		for _, m := range scanControls(tc.value) {
			if m.rule == bidiRule {
				n++
			}
		}
		if n != tc.errors {
			t.Errorf("%q: %d errors", tc.value, n)
		}
	}
	marks := scanControls(strings.Repeat("\u2068", 10000) + "\x1b\n\u2069")
	if len(marks) != maxBidiDepth+3 || !marks[maxBidiDepth].review || marks[maxBidiDepth+1].code != 27 || marks[maxBidiDepth+2].rule != bidiRule {
		t.Errorf("overflow lost synchronization: %d", len(marks))
	}
}

func TestUnicodeHistory(t *testing.T) {
	for _, tc := range []struct {
		source, old, current, want string
		position, end              int
	}{
		{"x", "\u202eabc\u202c", "\u202eabc\u202c", "", 0, 0},
		{"x", "\u202eabc\u202c", "\u202edef\u202c", "Review required: directional override (U+202E)", 1, 5},
		{"a\u200b", "a\u200b", "a\u200b\u200b", "U+200B", 3, 0},
		{"x", "hello\u200b", "he\u200bllo\u200b", "U+200B", 3, 0},
		{"x", "x", "--for\u200bce", "U+200B", 6, 0},
		{"use --force", "a\u200b b --force", "a b --for\u200bce", "inside a Git literal", 10, 0},
	} {
		po := func(v string) string { return fmt.Sprintf("msgid \"%s\"\nmsgstr \"%s\"\n", tc.source, v) }
		base := regressionCatalog(t, po(tc.old))
		data := "# new comment\n" + po(tc.current)
		head := regressionCatalog(t, data)
		got := unicodeFindings(t, "fr", data, &templateSnapshot{messages: head.index}, base, head)
		if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0].Occurrence != tc.position ||
			got[0].unicodeInfo.end != tc.end || !strings.Contains(got[0].unicodeInfo.diagnostic(got[0], false).Message, tc.want)) {
			t.Errorf("%q: %+v", tc.current, got)
		}
	}
}

func TestUnicodeExceptions(t *testing.T) {
	old := unicodeExceptions
	t.Cleanup(func() { unicodeExceptions = old })
	key := unicodeException{"fr", messageKey{id: "x"}, "", "msgstr", '\u200b', 2}
	unicodeExceptions = map[unicodeException]string{key: "test only"}
	data := "msgid \"x\"\nmsgstr \"a\u200b\u200b\""
	if got := unicodeFindings(t, "fr", data, nil, nil, nil); len(got) != 1 || got[0].Occurrence != 3 {
		t.Errorf("position: %+v", got)
	}
	if got := unicodeFindings(t, "es", data, nil, nil, nil); len(got) != 1 || got[0].Occurrence != 2 || got[0].unicodeInfo.end != 3 {
		t.Errorf("language: %+v", got)
	}
	unicodeExceptions[key] = " "
	if got := unicodeFindings(t, "fr", data, nil, nil, nil); len(got) != 1 || got[0].Occurrence != 2 || got[0].unicodeInfo.end != 3 {
		t.Errorf("reason: %+v", got)
	}
}

func TestIrishZeroWidthSpaces(t *testing.T) {
	raw, err := os.ReadFile("../test/fixtures/ga-zero-width.po")
	if err != nil {
		t.Fatal(err)
	}
	const escaped = `\342\200\213`
	for _, space := range []string{escaped, "\u200b"} {
		data := strings.ReplaceAll(string(raw), escaped, space)
		got := unicodeFindings(t, "ga", data, nil, nil, nil)
		if len(got) != 3 {
			t.Fatalf("expected three runs, got %+v", got)
		}
		offset := 0
		for i, want := range []struct {
			line, pos int
			text      string
		}{
			{4, 9, "tá cosc <U+200B><U+200B>ar líne nua"},
			{23, 220, "chuirfidh cosc <U+200B><U+200B>ar an rabhadh"},
			{42, 12, "braitheadh <U+200B><U+200B>úinéireacht"},
		} {
			offset += strings.Index(data[offset:], space+space)
			f := got[i]
			u := f.unicodeInfo
			if f.Rule != invisibleRule || f.Level != log.WarnLevel || f.FirstLine != want.line || f.Occurrence != want.pos ||
				u.end != want.pos+1 || u.absolute != offset || !strings.Contains(u.excerpt, want.text) ||
				!strings.Contains(u.fix, "keep the ordinary space") || strings.ContainsRune(u.excerpt, zeroWidthSpace) {
				t.Errorf("case %d: %+v %+v", i, f, u)
			}
			offset += 2 * len(space)
		}
		if clean := unicodeFindings(t, "ga", strings.ReplaceAll(data, space, ""), nil, nil, nil); len(clean) > 0 {
			t.Errorf("clean: %+v", clean)
		}
	}
}

func TestZeroWidthContext(t *testing.T) {
	for _, tc := range []struct {
		locale, value string
		level         log.Level
	}{
		{"th", "ภาษา\u200bไทย", 0},
		{"km", "ភាសា\u200bខ្មែរ", 0},
		{"th", "ภาษา\u200b\u200bไทย", log.WarnLevel},
		{"ga", "cosc \u200bar", log.WarnLevel},
		{"ga", "end\u200b", log.WarnLevel},
		{"fr", "g\u200bit push", log.ErrorLevel},
		{"fr", "git pu\u200bsh", log.ErrorLevel},
		{"fr", "git worktree a\u200bdd", log.ErrorLevel},
		{"fr", "git worktree \u200badd", log.WarnLevel},
		{"fr", "git config pull.\u200bff only", log.ErrorLevel},
		{"fr", "--fo\u200b\u200brce", log.ErrorLevel},
		{"th", "-\u200bf", log.ErrorLevel},
		{"fr", "core.auto\u200bcrlf", log.ErrorLevel},
		{"fr", "example.\u200borg", log.WarnLevel},
		{"fr", "mot-\u200bclé", log.WarnLevel},
	} {
		data := fmt.Sprintf("msgid \"git push --force -f core.autocrlf\"\nmsgstr \"%s\"", tc.value)
		got := unicodeFindings(t, tc.locale, data, nil, nil, nil)
		if tc.level == 0 && len(got) > 0 || tc.level != 0 && (len(got) != 1 || got[0].Level != tc.level) {
			t.Errorf("%q: %+v", tc.value, got)
		}
	}
}

func TestZeroWidthDottedNames(t *testing.T) {
	for _, tc := range []struct {
		source, target string
		level          log.Level
	}{
		{"See https://example.org/", "Voir https://example.\u200borg/", log.WarnLevel},
		{"See example.org", "Voir exam\u200bple.org", log.WarnLevel},
		{"See git.example.org", "Voir g\u200bit.example.org", log.WarnLevel},
		{"See https://user.name/", "Voir https://user.\u200bname/", log.WarnLevel},
		{"Mail me@user.name", "Écrire à me@user.\u200bname", log.WarnLevel},
		{"See https://core.autocrlf/", "Voir core.auto\u200bcrlf", log.WarnLevel},
		{"Set user.name", "Définir user.\u200bname", log.ErrorLevel},
		{"Set remote.origin.url", "Définir remote.ori\u200bgin.url", log.ErrorLevel},
		{"Set advice.detachedHead", "Définir advice.detached\u200bHead", log.ErrorLevel},
		{"git config example.org true", "git config example.\u200borg true", log.ErrorLevel},
		{"git -c example.org=true", "git -c example.\u200borg=true", log.ErrorLevel},
	} {
		data := fmt.Sprintf("msgid \"%s\"\nmsgstr \"%s\"", tc.source, tc.target)
		got := unicodeFindings(t, "fr", data, nil, nil, nil)
		if len(got) != 1 || got[0].Level != tc.level || strings.Contains(got[0].Reason, "Git literal") != (tc.level == log.ErrorLevel) {
			t.Errorf("%q: got %+v, want %v", tc.target, got, tc.level)
		}
	}
}

func TestZeroWidthRunsAcrossFragments(t *testing.T) {
	data := "msgid \"x\"\nmsgstr \"a\\342\\200\\213\"\n\"\\342\\200\\213\u200bb\u200b\""
	got := unicodeFindings(t, "fr", data, nil, nil, nil)
	if len(got) != 2 || got[0].FirstLine != 2 || got[0].LastLine != 3 || got[0].Occurrence != 2 || got[0].unicodeInfo.end != 4 || !strings.Contains(got[0].Reason, "3 consecutive") || got[1].Occurrence != 6 {
		t.Fatalf("%+v", got)
	}
}

func TestUnicodePluralBaseline(t *testing.T) {
	data := regressionHeader + "msgid \"x\"\nmsgid_plural \"xs\"\nmsgstr[0] \"a\"\nmsgstr[1] \"\u202eabc\u202c\"\n"
	base := regressionCatalog(t, data)
	snap := &templateSnapshot{messages: base.index}
	if got := unicodeFindings(t, "fr", data, snap, base, base); len(got) != 0 {
		t.Errorf("unchanged: %+v", got)
	}
	change := strings.Replace(data, "n != 1", "n > 1", 1)
	head := regressionCatalog(t, change)
	if got := unicodeFindings(t, "fr", change, snap, base, head); len(got) != 1 || !strings.Contains(got[0].unicodeInfo.evidence, "no comparable baseline") || got[0].SourceField != "msgstr[1]" {
		t.Errorf("formula changed: %+v", got)
	}
}

func TestUnicodeExcerpt(t *testing.T) {
	for _, tc := range []struct{ before, after, want string }{
		{"中\x1b[31m", "\u202e\n\t\u202c", "中<U+001B>[31m<U+200B><U+202E><U+000A><U+0009><U+202C>"},
		{"<U+200B>", "\\033", `\<U+200B><U+200B>\\033`},
		{strings.Repeat("é", 100), strings.Repeat("界", 100), "…" + strings.Repeat("é", 16) + "<U+200B>" + strings.Repeat("界", 16) + "…"},
		{"https://example.org/?token=secret", " text", "…****************<U+200B> text"},
	} {
		m := unicodeMark{code: zeroWidthSpace, position: 1, offset: len(tc.before)}
		if got := m.excerpt(redactUnicodeURLs(tc.before + "\u200b" + tc.after)); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
