package util

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
)

func checkPoWithMsgfmt(poFile string) ([]string, CheckResult) {
	if !Exist(poFile) {
		return []string{fmt.Sprintf(`fail to check "%s", does not exist`, poFile)}, CheckError
	}

	msgfmt, err := exec.LookPath("msgfmt")
	if err != nil {
		return []string{"no gettext programs found"}, CheckError
	}

	cmd := exec.Command(msgfmt,
		"-o",
		os.DevNull,
		"--check",
		"--statistics",
		poFile)
	return runMsgfmt(cmd)
}

func runMsgfmt(cmd *exec.Cmd) ([]string, CheckResult) {
	stderr, err := cmd.StderrPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return []string{err.Error()}, CheckError
	}

	var msgs []string
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) > 0 {
			msgs = append(msgs, line)
		}
	}
	if err := scanner.Err(); err != nil {
		// The child may still be blocked writing diagnostics to the pipe.
		_ = stderr.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return append(msgs, fmt.Sprintf("fail to read msgfmt diagnostics: %s", err)), CheckError
	}
	if err := cmd.Wait(); err != nil {
		// A nonzero exit alone does not prove a PO violation.
		return append(msgs, fmt.Sprintf("fail to check po: %s", err)), CheckError
	}
	return msgs, CheckPassed
}
