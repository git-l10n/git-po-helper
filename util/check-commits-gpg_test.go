package util

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestSignatureStatusOrder(t *testing.T) {
	err := exec.Command("sh", "-c", "exit 1").Run()
	for _, tc := range []struct {
		a, b, cause string
		want        CheckResult
	}{
		{"ERRSIG 0123", "NO_PUBKEY 0123", "public key unavailable", CheckPassed},
		{"BADSIG 0123", "FAILURE verify 1", "verification failed", CheckError},
		{"VALIDSIG 0123", "BADSIG 0123", "inconsistent verification status", CheckError},
		{"NO_PUBKEY 0123", "FAILURE verify 1", "verification failed", CheckError},
		{"NO_PUBKEY 0123", "ERRSIG", "verification failed", CheckError},
	} {
		first, second := "[GNUPG:] "+tc.a, "[GNUPG:] "+tc.b
		result, reason := signatureResult(first+"\n"+second, err)
		reversed, other := signatureResult(second+"\n"+first, err)
		if result != tc.want || reversed != result || reason != other || !strings.Contains(reason, tc.cause) {
			t.Errorf("%+v: got %v %q and %v %q", tc, result, reason, reversed, other)
		}
	}
}

func TestSignatureResult(t *testing.T) {
	const bad = "[GNUPG:] BADSIG 0123 Name"
	const valid = "[GNUPG:] VALIDSIG ABCD"
	dir := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	setTestEnv(t, "REAL_GIT", git)
	setTestEnv(t, "PATH", dir+":"+os.Getenv("PATH"))
	setTestEnv(t, "GITHUB_ACTIONS", "")
	setTestEnv(t, "GITHUB_EVENT_NAME", "")
	const script = `#!/bin/sh
test "$1" = verify-commit || exec "$REAL_GIT" "$@"
test "$*" = "verify-commit --raw 0123456789" || exit 125
echo "签名信息 [GNUPG:] BADSIG" >&2
printf '%s\n' "$STATUS" >&2
test "$CODE" != signal || kill -TERM $$
exit "$CODE"
`
	stub := filepath.Join(dir, "git")
	if err := os.WriteFile(stub, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	commit := newCommitLog("0123456789")
	var history adviceHistory
	setTestEnv(t, "CODE", "1")
	if commit.checkGpg(&history) != CheckPassed {
		t.Fatal("verified unsigned commit")
	}
	commit.Meta["gpgsig"] = true
	const key = "check-commits--no-gpg"
	old := viper.Get(key)
	viper.Set(key, true)
	skipped := commit.checkGpg(&history)
	viper.Set(key, old)
	if skipped != CheckPassed {
		t.Fatal("verified despite --no-gpg")
	}
	for _, tc := range []struct {
		status, code string
		want         CheckResult
	}{
		{bad, "1", CheckFailed},
		{"[GNUPG:] NO_PUBKEY 0123", "1", CheckPassed},
		{"[GNUPG:] NO_PUBKEY 0123", "128", CheckError},
		{"[GNUPG:] ERRSIG 0123", "1", CheckError},
		{bad + "\n[GNUPG:] FAILURE verify 1", "1", CheckError},
		{bad + "\n" + valid, "1", CheckError},
		{bad, "0", CheckError},
		{bad, "signal", CheckError},
		{bad, "128", CheckError},
		{"[GNUPG:] BADSIG_EXTRA", "1", CheckError},
		{"[GNUPG:] BADSIG", "1", CheckError},
		{"[GNUPG:] VALIDSIG", "0", CheckError},
		{"[GNUPG:] NEWSIG", "0", CheckError},
		{"[GNUPG:] GOODSIG 0123 Name", "0", CheckError},
		{"[GNUPG:] NEWSIG\n[GNUPG:] GOODSIG 0123 Name\n" + valid, "0", CheckPassed},
		{"", "1", CheckError},
		{"", "0", CheckPassed},
		{valid, "0", CheckPassed},
	} {
		setTestEnv(t, "STATUS", tc.status)
		setTestEnv(t, "CODE", tc.code)
		if got := commit.checkGpg(&history); got != tc.want {
			t.Errorf("status %q exit %s: got %v, want %v", tc.status, tc.code, got, tc.want)
		}
	}
	setTestEnv(t, "PATH", t.TempDir())
	if commit.checkGpg(&history) != CheckError {
		t.Fatal("missing Git should fail verification")
	}
	setTestEnv(t, "PATH", dir)
	if commit.checkGpg(&history) != CheckPassed {
		t.Fatal("verification did not recover")
	}
}
