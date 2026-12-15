package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMsgfmtProcessErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "valid.po")
	if err := os.WriteFile(path, []byte("msgid \"ok\"\nmsgstr \"ok\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, script, diagnostic string
	}{
		{"start", "", "missing-msgfmt"},
		{"signal", "kill -TERM $$", "fail to check po"},
		{"unknown", "exit 1", "fail to check po"},
		{"pipe", "printf '%0200000d' 1 >&2", "fail to read msgfmt diagnostics"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", tc.script)
			if tc.script == "" {
				cmd = exec.Command(filepath.Join(t.TempDir(), "missing-msgfmt"))
			}
			msgs, result := runMsgfmt(cmd, path)
			if result != CheckError || len(msgs) != 1 || !strings.Contains(msgs[0], tc.diagnostic) {
				t.Fatalf("result %v, diagnostics %q", result, msgs)
			}
			if cmd.Process != nil && cmd.ProcessState == nil {
				t.Fatal("msgfmt was not reaped")
			}
			msgs, result = runMsgfmt(exec.Command("sh", "-c", "echo statistics >&2"), path)
			if result != CheckPassed || len(msgs) != 1 || msgs[0] != "statistics" {
				t.Fatalf("retry result %v, diagnostics %q", result, msgs)
			}
		})
	}
}

func TestMsgfmtDeclarationEvidence(t *testing.T) {
	const header = `msgid ""
msgstr ""
"Project-Id-Version: Example 1\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

`
	const singular = "msgid \"item\"\nmsgstr \"Item\"\n"
	const plural = "msgid \"one\"\nmsgid_plural \"many\"\nmsgstr[0] \"one\"\n"
	if hasPoViolation([]byte(header + singular + "#~ msgid \"item\"\n#~ msgstr \"old\"\n")) {
		t.Fatal("obsolete entries should not count toward active duplicates")
	}
	for _, tc := range []struct {
		name, body string
		want       CheckResult
	}{
		{"missing", "msgid \"item\"\n", CheckFailed},
		{"quote", "msgid \"item\"\nmsgstr \"Item\n", CheckFailed},
		{"format", "#, c-format\nmsgid \"value: %s\"\nmsgstr \"value: %d\"\n", CheckFailed},
		{"equivalent lengths", "#, c-format\nmsgid \"%Ld %Lu\"\nmsgstr \"%lld %llu\"\n", CheckPassed},
		{"repeated", "#, c-format\nmsgid \"%s\"\nmsgstr \"%1$s %1$s\"\n", CheckPassed},
		{"conflicting repeat", "#, c-format\nmsgid \"%s\"\nmsgstr \"%1$s %1$d\"\n", CheckFailed},
		{"wrong position", "#, c-format\nmsgid \"%s %d\"\nmsgstr \"%2$s %1$d\"\n", CheckFailed},
		{"reordered", "#, c-format\nmsgid \"%s %% %d\"\nmsgstr \"%2$i %% %1$s\"\n", CheckPassed},
		{"precision", "#, c-format\nmsgid \"%.*s %d\"\nmsgstr \"%3$d %2$.*1$s\"\n", CheckPassed},
		{"literal", "#, c-format\nmsgid \"%%s\"\nmsgstr \"%%d\"\n", CheckPassed},
		{"unflagged", "msgid \"%s\"\nmsgstr \"%d\"\n", CheckPassed},
		{"fuzzy", "#, fuzzy, c-format\nmsgid \"%s\"\nmsgstr \"%d\"\n", CheckPassed},
		{"duplicate", singular + singular, CheckFailed},
		{"few forms", plural, CheckFailed},
		{"index gap", plural + "msgstr[2] \"many\"\n", CheckFailed},
		{"swapped", "msgid \"one\"\nmsgid_plural \"many\"\nmsgstr[1] \"many\"\nmsgstr[0] \"one\"\n", CheckFailed},
		{"adjacent", "msgid \"hello\" \" world\"\nmsgstr \"hi\"\n", CheckPassed},
		{"trailing quote", "msgid \"hello\"\nmsgstr \"hi\"\"\n", CheckFailed},
		{"plural", plural + "msgstr[1] \"many\"\n", CheckPassed},
		{"contexts", singular + "msgctxt \"noun\"\n" + singular, CheckPassed},
		{"obsolete", singular + "#~ msgid \"previous\"\n#~ msgstr \"old\"\n", CheckPassed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "en.po")
			data := []byte(header + tc.body)
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			if msgs, got := checkPoWithMsgfmt(file); got != tc.want {
				t.Fatalf("got %v, want %v: %q", got, tc.want, msgs)
			}
			if hasPoViolation(data) != (tc.want == CheckFailed) {
				t.Fatal("unexpected independent classification")
			}
			if tc.want == CheckPassed {
				if _, got := runMsgfmt(exec.Command("sh", "-c", "exit 1"), file); got != CheckError {
					t.Fatal("nonzero exit for valid input must remain an execution error")
				}
			}
			if _, got := runMsgfmt(exec.Command("sh", "-c", "kill -TERM $$"), file); got != CheckError {
				t.Fatal("signal must take precedence")
			}
		})
	}
}
