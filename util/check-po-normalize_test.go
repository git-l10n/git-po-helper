package util

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExtractPoForChecks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("TMPDIR", t.TempDir())
	logPath := filepath.Join(dir, "input")
	t.Setenv("INPUT", logPath)
	script := `#!/bin/sh
echo "$@" >>"$INPUT"
/bin/cat >>"$INPUT"
printf '%s\n' "$OUTPUT"
exit "$STATUS"
`
	if err := os.WriteFile(filepath.Join(dir, "msgcat"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	const direct = "#= c-format\nmsgid\"Hi %s\"\nmsgstr\"Salut %d\"\n"
	got, err := extractPoForChecks("a.po", "rev", []byte(direct))
	if err != nil || got.Normalized != nil || len(got.Original) != 1 || got.Original[0].Fields[1].Value != "Salut %d" {
		t.Fatalf("direct: %+v, %v", got, err)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatal("unexpected msgcat invocation")
	}

	const input = "#= c-format\nmsgid\"Hi %s\"\nmsgstr bad\nmsgid \"B\"\nmsgstr bad\n"
	const body = "\nmsgid \"Hi %s\"\nmsgstr \"Salut %d\"\nmsgid \"B\"\nmsgstr \"\""
	for _, tc := range []struct {
		output, status string
		ok             bool
	}{
		{"#, c-format" + body, "1", false},
		{"", "0", false},
		{"invalid", "0", false},
		{"# = c-format" + body, "0", true},
		{"#, c-format" + body, "0", true},
	} {
		t.Setenv("OUTPUT", tc.output)
		t.Setenv("STATUS", tc.status)
		got, err := extractPoForChecks("a.po", "rev", []byte(input))
		if (err == nil) != tc.ok || len(got.Original) != 2 || (got.Original[0].DecodeErr == nil) != tc.ok ||
			got.Original[0].Lines[0].Raw != "#= c-format" || got.Original[0].LastLine != 3 {
			t.Fatalf("original: %+v, %v", got, err)
		}
		if tc.ok {
			if len(got.Normalized) != 2 || got.Normalized[0].Fields[1].Value != "Salut %d" ||
				got.Normalized[0].Lines[0].Raw+body != tc.output {
				t.Fatalf("normalized: %+v", got.Normalized)
			}
		} else if got.Normalized != nil {
			t.Fatalf("accepted failed normalization: %+v", got.Normalized)
		}
		if data, err := os.ReadFile(logPath); err != nil || string(data) != "--no-wrap --force-po -\n"+input {
			t.Fatalf("invocation: %q, %v", data, err)
		}
		if err := os.Remove(logPath); err != nil {
			t.Fatal(err)
		}
		if files, err := os.ReadDir(os.TempDir()); err != nil || len(files) != 0 {
			t.Fatalf("temporary files: %v, %v", files, err)
		}
	}
}

func TestExtractPoMissingMsgcat(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	got, err := extractPoForChecks("a.pot", "", []byte("msgid \"a\"\nmsgstr bad"))
	if !errors.Is(err, exec.ErrNotFound) || len(got.Original) != 1 || got.Normalized != nil {
		t.Fatalf("missing tool: %+v, %v", got, err)
	}
}

func TestRecoverPoIdentity(t *testing.T) {
	const plain = "# = c-format\nmsgid \"a\"\nmsgstr bad\n"
	const context = "#= c-format\nmsgctxt \"\"\nmsgid \"a\"\nmsgstr bad\n"
	const plural = "msgid \"p\"\nmsgid_plural \"ps\"\n"
	const one = "msgstr[1] bad\n"
	const zero = "msgstr[0] \"original\"\n"
	const a = "#, c-format\nmsgid \"a\"\nmsgstr \"A\"\n"
	const b = "msgctxt \"\"\nmsgid \"a\"\nmsgstr \"B\"\n"
	const p = plural + "msgstr[0] \"copy\"\nmsgstr[1] \"many\"\n"
	decode := func(input string) []decodedPoEntry {
		entries, _ := decodePoCatalog("file.po", "rev", []byte(input))
		return entries
	}
	got := decode(plain + context + plural + one + zero)
	if err := recoverPoEntries(got, decode(p+b+a)); err != nil {
		t.Fatal(err)
	}
	if got[0].Fields[1].Value != "A" || got[0].Lines[0].Kind != poLineComment ||
		got[1].Fields[2].Value != "B" || got[1].Lines[0].Kind != poLineFlagHashEq ||
		got[2].Fields[2].Value != "many" || got[2].Fields[2].FirstLine != 10 ||
		got[2].Fields[3].Value != "original" {
		t.Fatalf("incorrect recovery: %+v", got)
	}
	padded := decode(plural + "msgstr[00] bad\nmsgstr[01] bad\n")
	if err := recoverPoEntries(padded, decode(p)); err != nil {
		t.Fatal(err)
	}
	if fields := padded[0].Fields; fields[2].Index != "00" || fields[2].Value != "copy" ||
		fields[3].Index != "01" || fields[3].Value != "many" {
		t.Fatalf("incorrect padded indices: %+v", fields)
	}
	for _, tc := range []struct{ input, copy string }{
		{plain + context, a + a}, {plain + plain, a + b}, {plain, b}, {plain + context, a},
		{plain, a + b}, {plain + "junk\n", a}, {plain + "msgstr bad\n", a},
		{plural + one, p}, {plural + one + one, p}, {plural + zero, p},
		{plural + zero + one, plural + zero + zero},
		{plural + zero + "msgstr[00] bad\n", p},
		{"msgid \"p\"\nmsgid_plural \"other\"\n" + one + zero, p},
		{"msgid \"p\"\nmsgstr bad\n", p},
		{"msgid bad\nmsgstr bad\n", a},
	} {
		entries := decode(tc.input)
		before := entries[0].DecodeErr
		if err := recoverPoEntries(entries, decode(tc.copy)); err == nil || entries[0].DecodeErr != before {
			t.Errorf("unsafe mapping: %+v", tc)
		}
	}
}
