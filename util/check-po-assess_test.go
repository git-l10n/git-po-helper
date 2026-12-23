package util

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	log "github.com/sirupsen/logrus"
)

// Pass a nil rule set when disabled. Rules see the reliable subset even
// if msgfmt failed, and cannot depend on the native diagnostics.
func (r msgfmtResult) assessPo(path, revision string, data []byte, readErr error,
	rules func([]decodedPoEntry, *FormatFindings)) poAssessment {
	if rules == nil {
		return poAssessment{native: r, status: r.status}
	}
	return r.assessCatalog(path, revision, data, readErr, genericProject, func(entries []decodedPoEntry, out *FormatFindings, _ bool) {
		rules(entries, out)
	})
}

func TestPoAssessment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	input := []byte(`#=c-format
msgid"%s"msgstr"%d"
msgid "unknown"
msgstr bad
msgid "tail"
msgstr "tail\n"
`)
	script := `#!/bin/sh
/bin/cat >/dev/null
case "$MODE" in
disabled) : >"$MARK"; exit 1 ;;
reject) echo "msgcat: found 1 fatal error" >&2; exit 1 ;;
unknown) exit 1 ;;
signal) kill -TERM $$ ;;
esac
printf '%s' "$COPY"
`
	t.Setenv("COPY", `msgid "%s" msgstr "%d"
msgid "unknown" msgstr "ok"
msgid "tail" msgstr "tail\n"`)
	passed := msgfmtResult{}
	rejected := msgfmtResult{status: CheckFailed, lines: []msgfmtLine{{text: "syntax error"}}}
	failed := msgfmtResult{status: CheckError, err: exec.ErrNotFound}
	want := []FormatFinding{
		{FormatFindingKey: FormatFindingKey{Path: "a.po", Revision: "rev", FirstLine: 1, LastLine: 2, EntryInstance: 1, MsgID: "%s", HasForm: true, Reason: "type"}, Level: log.ErrorLevel},
		{FormatFindingKey: FormatFindingKey{Path: "a.po", Revision: "rev", FirstLine: 5, LastLine: 6, EntryInstance: 3, MsgID: "tail", HasForm: true, Reason: "newline"}, Level: log.ErrorLevel},
	}
	for _, tc := range []struct {
		native  msgfmtResult
		mode    string
		status  CheckResult
		missing bool
	}{
		{rejected, "absent", CheckError, true},
		{passed, "ok", CheckFailed, false},
		{rejected, "ok", CheckFailed, false},
		{rejected, "reject", CheckFailed, false},
		{passed, "reject", CheckError, true},
		{failed, "reject", CheckError, true},
		{failed, "ok", CheckError, false},
		{rejected, "unknown", CheckError, true},
		{rejected, "signal", CheckError, true},
		{passed, "ok", CheckFailed, false},
	} {
		if tc.mode == "ok" {
			if err := os.WriteFile(filepath.Join(dir, "msgcat"), []byte(script), 0755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("MODE", tc.mode)
		var ids []string
		got := tc.native.assessPo("a.po", "rev", input, nil, func(entries []decodedPoEntry, findings *FormatFindings) {
			for _, e := range entries {
				id, target := e.Fields[0].Value, e.Fields[1].Value
				ids = append(ids, id)
				var reason string
				switch {
				case e.Lines[0].Kind == poLineFlagHashEq && target == "%d":
					reason = "type"
				case target == "tail\n":
					reason = "newline"
				default:
					continue
				}
				findings.Add(FormatFinding{FormatFindingKey: FormatFindingKey{
					Path: e.Path, Revision: e.Revision, FirstLine: e.FirstLine, LastLine: e.LastLine,
					EntryInstance: e.Instance, MsgID: id, HasForm: true, Reason: reason}, Level: log.ErrorLevel})
			}
		})
		expected := []string{"%s", "tail"}
		if tc.mode == "ok" {
			expected = []string{"%s", "unknown", "tail"}
		}
		if !reflect.DeepEqual(ids, expected) || !reflect.DeepEqual(got.findings.Ordered(), want) ||
			!reflect.DeepEqual(got.native, tc.native) || got.status != tc.status || (got.extractionErr != nil) != tc.missing {
			t.Errorf("%+v: ids %v, got %+v", tc, ids, got)
		}
	}
	mark := filepath.Join(dir, "invoked")
	t.Setenv("MARK", mark)
	t.Setenv("MODE", "disabled")
	if got := passed.assessPo("a.po", "", input, nil, nil); got.status != CheckPassed || got.extractionErr != nil {
		t.Fatal(got)
	}
	if _, err := os.Stat(mark); !os.IsNotExist(err) {
		t.Fatal("disabled check ran msgcat")
	}
	t.Setenv("MODE", "ok")
	warn := func(_ []decodedPoEntry, f *FormatFindings) { f.Add(FormatFinding{Level: log.WarnLevel}) }
	if got := passed.assessPo("a.po", "", input, nil, warn); got.status != CheckPassed {
		t.Fatal(got)
	}
	if got := rejected.assessPo("a.po", "", nil, io.ErrUnexpectedEOF, warn); got.status != CheckError || !errors.Is(got.extractionErr, io.ErrUnexpectedEOF) {
		t.Fatal(got)
	}
}
