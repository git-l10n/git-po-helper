package util

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func checkPoWithMsgfmt(poFile string) ([]string, CheckResult) {
	if !Exist(poFile) {
		return []string{fmt.Sprintf(`fail to check "%s", does not exist`, poFile)}, CheckError
	}

	msgfmt, err := exec.LookPath("msgfmt")
	if err != nil {
		return []string{"no gettext programs found"}, CheckError
	}

	return runMsgfmt(poCheckCommand(msgfmt, poFile))
}

func poCheckCommand(msgfmt, file string) *exec.Cmd {
	return exec.Command(msgfmt, "-o", os.DevNull, "--check", "--statistics", file)
}

// GNU msgfmt uses status 1 for both catalog rejections and I/O errors.
// gettext can report either the basename or the invocation path. A wrapper
// or a file diagnostic with a similar suffix is not a catalog rejection.
var msgfmtRejection = regexp.MustCompile(`^(found 1 fatal error|found ([2-9]|[1-9][0-9]+) fatal errors|too many errors, aborting)$`)

func isMsgfmtRejection(program, line string) bool {
	summary, ok := strings.CutPrefix(line, "msgfmt: ")
	if !ok && filepath.Base(program) == "msgfmt" {
		summary, ok = strings.CutPrefix(line, program+": ")
	}
	return ok && msgfmtRejection.MatchString(summary)
}

func runMsgfmt(cmd *exec.Cmd) ([]string, CheckResult) {
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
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
		msgs = append(msgs, fmt.Sprintf("fail to check po: %s", err))
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			for _, line := range msgs {
				if isMsgfmtRejection(cmd.Args[0], line) {
					return msgs, CheckFailed
				}
			}
		}
		return msgs, CheckError
	}
	return msgs, CheckPassed
}
