package util

import (
	"fmt"
	"strings"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestCoreParseOffset(t *testing.T) {
	for input, want := range map[string]string{
		"invalid field at line 10":                      "invalid field",
		"ambiguous msgcat entry at copy line 12":        "ambiguous msgcat entry",
		"cannot match msgcat entry at original line 34": "cannot match msgcat entry",
	} {
		if got := coreParseOffset.ReplaceAllString(input, ""); got != want {
			t.Errorf("core extraction error %q: got %q, want %q", input, got, want)
		}
	}
}

func TestCoreReportLocations(t *testing.T) {
	defer log.SetLevel(log.GetLevel())
	log.SetLevel(log.DebugLevel)
	const original = `msgctxt "left"
msgid "one"
msgid_plural "many"
msgstr[0] "a"
msgstr[1] "b"

msgctxt "right"
msgid "one"
msgid_plural "many"
msgstr[0] "a"
msgstr[1] "b"
`
	const merged = `msgctxt "right"
msgid "one"
msgid_plural "many"
msgstr[0] "a"
msgstr[1] ""
"b"

msgid "new"
msgstr ""

#, fuzzy
#| msgid "one"
msgctxt "left"
msgid "one!"
msgid_plural "many"
msgstr[0] "a"
msgstr[1] "b"
`
	const path = "/tmp/tmp-core-po.72"
	const prompt = "[a b/fr.po] (core)"
	for _, tc := range []struct {
		src            string
		copyLine, want int
	}{
		{original, 4, 10}, {original, 6, 11}, {original, 9, 0}, {original, 17, 0},
		{original + "\n" + original, 4, 0},
		{strings.Replace(original, "right", "left", 1), 4, 0},
		{strings.ReplaceAll(original, "many", "many!"), 4, 0},
		{strings.ReplaceAll(original, "msgstr[1]", "msgstr[2]"), 6, 0},
		{strings.ReplaceAll(original, "msgstr[1] \"b\"", "msgstr[1] \"bad"), 6, 0},
	} {
		native := fmt.Sprintf("%s:%d:2: native issue", path, tc.copyLine)
		a := poAssessment{core: newCoreLocations([]byte(tc.src), []byte(merged), path), native: msgfmtResult{input: path, status: CheckFailed, lines: []msgfmtLine{{msgfmtDiagnostic, native}}}}
		a.findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{Rule: "format.compatibility", Reason: "Go issue", FirstLine: tc.copyLine}, Level: log.ErrorLevel, NativeDetails: []string{native}})
		out := adviceOutput(t, func() { a.reportCatalog(prompt, prompt, "Core") })
		want := prompt
		if tc.want > 0 {
			want = fmt.Sprintf("[a b/fr.po:%d] (core)", tc.want)
		}
		if strings.Contains(out, "tmp-core-po") || strings.Contains(out, ":2: native") || !strings.Contains(out, want+"  native issue") || !strings.Contains(out, want+"  Go issue") {
			t.Errorf("copy line %d, want %s:\n%s", tc.copyLine, want, out)
		}
	}
}
