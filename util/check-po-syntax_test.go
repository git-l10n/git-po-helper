package util

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMsgfmtProcessErrors(t *testing.T) {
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
			msgs, result := runMsgfmt(cmd)
			if result != CheckError || len(msgs) != 1 || !strings.Contains(msgs[0], tc.diagnostic) {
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
