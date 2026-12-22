package util

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMsgfmtProcessErrors(t *testing.T) {
	for _, tc := range []struct {
		name, script, diagnostic string
	}{
		{"start", "", "missing-msgfmt"},
		{"signal", "kill -TERM $$", "fail to check po"},
		{"io", "echo 'msgfmt: cannot open input file' >&2; exit 1", "cannot open"},
		{"unknown", "exit 1", "fail to check po"},
		{"pipe", "printf '%0200000d' 1 >&2", "fail to read msgfmt diagnostics"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", tc.script)
			if tc.script == "" {
				cmd = exec.Command(filepath.Join(t.TempDir(), "missing-msgfmt"))
			}
			msgs, result := runMsgfmt(cmd)
			if result != CheckError || len(msgs) == 0 || !strings.Contains(msgs[0], tc.diagnostic) {
				t.Fatalf("result %v, diagnostics %q", result, msgs)
			}
			if cmd.Process != nil && cmd.ProcessState == nil {
				t.Fatal("msgfmt was not reaped")
			}
			msgs, result = runMsgfmt(exec.Command("sh", "-c", "echo statistics >&2"))
			if result != CheckPassed || len(msgs) != 1 || msgs[0] != "statistics" {
				t.Fatalf("retry result %v, diagnostics %q", result, msgs)
			}
		})
	}
}

func TestMsgfmtRejectionSummary(t *testing.T) {
	// Replay C-locale summaries without requiring multiple gettext installs.
	// See gettext-tools/src/msgfmt.c (0.15, 0.19.8.1 and 0.21) and
	// gettext-tools/src/po-lex.c (0.14.6) for the error limit.
	const program = "/opt/gettext tools/bin/msgfmt"
	for _, tc := range []struct {
		name, stderr string
		status       int
		want         CheckResult
	}{
		{"singular", "msgfmt: found 1 fatal error", 1, CheckFailed},
		{"plural", "fr.po:4: syntax error\nmsgfmt: found 2 fatal errors", 1, CheckFailed},
		{"path and statistics", program + ": found 12 fatal errors\n1 translated message.", 1, CheckFailed},
		{"error limit", "msgfmt: too many errors, aborting", 1, CheckFailed},
		{"wrapper", "wrapper: found 1 fatal error", 1, CheckError},
		{"nested", "wrapper: msgfmt: found 1 fatal error", 1, CheckError},
		{"different executable", "/other/bin/msgfmt: found 1 fatal error", 1, CheckError},
		{"location", "msgfmt: fr.po:4: found 1 fatal error", 1, CheckError},
		{"io", "msgfmt: cannot open input file: too many errors, aborting", 1, CheckError},
		{"suffix", "msgfmt: found 1 fatal error in wrapper", 1, CheckError},
		{"zero", "msgfmt: found 0 fatal errors", 1, CheckError},
		{"bad plural", "msgfmt: found 1 fatal errors", 1, CheckError},
		{"wrong status", "msgfmt: found 1 fatal error", 2, CheckError},
		{"success", "msgfmt: found 1 fatal error", 0, CheckPassed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", `printf '%s\n' "$1" >&2; exit "$2"`, "sh", tc.stderr, fmt.Sprint(tc.status))
			cmd.Args[0] = program
			if msgs, got := runMsgfmt(cmd); got != tc.want {
				t.Fatalf("got %v, want %v: %q", got, tc.want, msgs)
			}
		})
	}
}

func TestMsgfmtCatalogResults(t *testing.T) {
	const header = `msgid ""
msgstr ""
"Project-Id-Version: Example 1\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

`
	const singular = "msgid \"item\"\nmsgstr \"Item\"\n"
	const greeting = "#, c-format\nmsgid \"Hi %s\"\n"
	const plural = "msgid \"one\"\nmsgid_plural \"many\"\nmsgstr[0] \"one\"\n"
	// Keep the PO escapes as written, including literal backslashes.
	pluralEntry := func(id, pluralID, first, second string) string {
		return fmt.Sprintf("msgid \"%s\"\nmsgid_plural \"%s\"\nmsgstr[0] \"%s\"\nmsgstr[1] \"%s\"\n",
			id, pluralID, first, second)
	}
	for _, tc := range []struct {
		name, body string
		want       CheckResult
	}{
		{"too many errors", strings.Repeat("msgid \"item\"\n", 60), CheckFailed},
		{"missing", "msgid \"item\"\n", CheckFailed},
		{"quote", "msgid \"item\"\nmsgstr \"Item\n", CheckFailed},
		{"format", "#, c-format\nmsgid \"value: %s\"\nmsgstr \"value: %d\"\n", CheckFailed},
		{"missing argument", greeting + "msgstr \"Hallo\"\n", CheckFailed},
		{"extra argument", greeting + "msgstr \"Hallo %s %d\"\n", CheckFailed},
		{"position gap", greeting + "msgstr \"Hallo %2$s\"\n", CheckFailed},
		{"mixed positions", greeting + "msgstr \"Hallo %s %1$s\"\n", CheckFailed},
		{"mixed width", "#, c-format\nmsgid \"%*d\"\nmsgstr \"%2$*d\"\n", CheckFailed},
		{"mixed precision", "#, c-format\nmsgid \"%.*d\"\nmsgstr \"%.*1$d\"\n", CheckFailed},
		{"stars", "#, c-format\nmsgid \"%*.*s\"\nmsgstr \"%3$*1$.*2$s\"\n", CheckPassed},
		{"untranslated", greeting + "msgstr \"\"\n", CheckPassed},
		{"unknown directive", greeting + "msgstr \"Hallo %Q\"\n", CheckFailed},
		{"plural omission", "#, c-format\nmsgid \"%d item\"\nmsgid_plural \"%d items\"\nmsgstr[0] \"One\"\nmsgstr[1] \"%d\"\n", CheckPassed},
		{"initial newline", "msgid \"Hi\"\nmsgstr \"\\nHallo\"\n", CheckFailed},
		{"final newline", "msgid \"Hi\\n\"\nmsgstr \"Hallo\"\n", CheckFailed},
		{"plural initial newline", pluralEntry("one", "many", "\\none", "many"), CheckFailed},
		{"plural final newline", pluralEntry("one\\n", "many\\n", "one\\n", "many"), CheckFailed},
		{"plural source newline", pluralEntry("one", "many\\n", "one", "many"), CheckFailed},
		{"plural empty later form", pluralEntry("one\\n", "many\\n", "one\\n", ""), CheckFailed},
		{"plural matching newlines", pluralEntry("\\none\\n", "\\nmany\\n", "\\none\\n", "\\nmany\\n"), CheckPassed},
		{"plural literal backslash", pluralEntry("one", "many", "one", "many\\\\n"), CheckPassed},
		{"plural untranslated", pluralEntry("one\\n", "many\\n", "", ""), CheckPassed},
		{"plural fuzzy", "#, fuzzy\n" + pluralEntry("one", "many", "one", "many\\n"), CheckPassed},
		{"literal backslash", "msgid \"Hi\\n\"\nmsgstr \"Hallo\\\\n\"\n", CheckFailed},
		{"literal n", "msgid \"Hi\"\nmsgstr \"Hallo\\\\n\"\n", CheckPassed},
		{"numeric newline", "msgid \"Hi\\012\"\nmsgstr \"Hallo\\n\"\n", CheckPassed},
		{"fuzzy newline", "#, fuzzy\nmsgid \"Hi\\n\"\nmsgstr \"Hallo\"\n", CheckPassed},
		{"obsolete newline", singular + "#~ msgid \"Hi\\n\"\n#~ msgstr \"Hallo\"\n", CheckPassed},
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
			if tc.want == CheckPassed {
				if _, got := runMsgfmt(exec.Command("sh", "-c", "exit 1")); got != CheckError {
					t.Fatal("nonzero exit for valid input must remain an execution error")
				}
			}
			if _, got := runMsgfmt(exec.Command("sh", "-c", "kill -TERM $$")); got != CheckError {
				t.Fatal("signal must take precedence")
			}
		})
	}
}

func TestMsgfmtCapture(t *testing.T) {
	const stats = "2 translated messages, 1 fuzzy translation, 3 untranslated messages."
	const summary = "msgfmt: found 1 fatal error"
	const detail = "fr.po:4: syntax error"
	cmd := exec.Command("sh", "-c", `printf '%s\n' "$@" >&2; exit 1`, "sh",
		detail, "", "  continuation", summary, stats)
	result := collectMsgfmt(cmd)
	want := []msgfmtLine{
		{msgfmtDiagnostic, detail},
		{msgfmtDiagnostic, ""},
		{msgfmtDiagnostic, "  continuation"},
		{msgfmtSummary, summary},
		{msgfmtStatistics, stats},
	}
	if result.status != CheckFailed || !slices.Equal(result.lines, want) {
		t.Fatalf("capture = %+v", result)
	}
	expected := []string{detail, "  continuation", summary, stats, "fail to check po: exit status 1"}
	for range 2 {
		msgs, status := result.messages()
		if status != CheckFailed || !slices.Equal(msgs, expected) {
			t.Fatalf("status %v, diagnostics %q", status, msgs)
		}
	}
}
