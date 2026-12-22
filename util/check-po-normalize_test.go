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
		if (err == nil) != tc.ok || len(got.Original) != 2 || got.Original[0].DecodeErr == nil ||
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
