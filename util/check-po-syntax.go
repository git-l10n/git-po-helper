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
	return collectPoSyntax(poFile).messages()
}

func collectPoSyntax(poFile string) msgfmtResult {
	if !Exist(poFile) {
		return msgfmtResult{status: CheckError, err: fmt.Errorf(`fail to check "%s", does not exist`, poFile)}
	}

	msgfmt, err := exec.LookPath("msgfmt")
	if err != nil {
		return msgfmtResult{status: CheckError, err: fmt.Errorf("no gettext programs found")}
	}

	return collectMsgfmt(poCheckCommand(msgfmt, poFile))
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

type msgfmtLineKind uint8

const (
	msgfmtDiagnostic msgfmtLineKind = iota
	msgfmtSummary
	msgfmtStatistics
)

type msgfmtLine struct {
	kind msgfmtLineKind
	text string
}

// Keep stderr in order, separate from the process error added by the helper.
type msgfmtResult struct {
	input  string
	status CheckResult
	lines  []msgfmtLine
	err    error
}

// messages adapts the captured result to the existing section reporters.
func (r msgfmtResult) messages() ([]string, CheckResult) {
	var msgs []string
	for _, line := range r.lines {
		if line.text != "" {
			msgs = append(msgs, line.text)
		}
	}
	if r.err != nil {
		msgs = append(msgs, r.err.Error())
	}
	return msgs, r.status
}

var msgfmtStats = regexp.MustCompile(`^[0-9]+ translated messages?(, [0-9]+ fuzzy translations?)?(, [0-9]+ untranslated messages?)?\.$`)

func runMsgfmt(cmd *exec.Cmd) ([]string, CheckResult) {
	return collectMsgfmt(cmd).messages()
}

func collectMsgfmt(cmd *exec.Cmd) msgfmtResult {
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	stderr, err := cmd.StderrPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return msgfmtResult{status: CheckError, err: err}
	}

	result := msgfmtResult{input: cmd.Args[len(cmd.Args)-1]}
	if result.input == "-" {
		result.input = "<stdin>"
	}
	var rejected bool
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		line := scanner.Text()
		kind := msgfmtDiagnostic
		switch {
		case isMsgfmtRejection(cmd.Args[0], line):
			kind = msgfmtSummary
			rejected = true
		case msgfmtStats.MatchString(line):
			kind = msgfmtStatistics
		}
		result.lines = append(result.lines, msgfmtLine{kind, line})
	}
	if err := scanner.Err(); err != nil {
		// The child may still be blocked writing diagnostics to the pipe.
		_ = stderr.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		result.status = CheckError
		result.err = fmt.Errorf("fail to read msgfmt diagnostics: %w", err)
		return result
	}
	if err := cmd.Wait(); err != nil {
		result.err = fmt.Errorf("fail to check po: %w", err)
		result.status = CheckError
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && rejected {
			result.status = CheckFailed
		}
	}
	return result
}
