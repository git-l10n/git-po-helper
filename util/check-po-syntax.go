package util

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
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

	cmd := exec.Command(msgfmt,
		"-o",
		os.DevNull,
		"--check",
		"--statistics",
		poFile)
	return runMsgfmt(cmd, poFile)
}

func runMsgfmt(cmd *exec.Cmd, poFile string) ([]string, CheckResult) {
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
			data, readErr := os.ReadFile(poFile)
			if readErr != nil {
				return append(msgs, readErr.Error()), CheckError
			}
			if hasPoViolation(data) {
				return msgs, CheckFailed
			}
		}
		return msgs, CheckError
	}
	return msgs, CheckPassed
}

// Only corroborate a normal msgfmt rejection. An unsupported input construct
// or a localized diagnostic alone does not establish a translation error.
func hasPoViolation(data []byte) bool {
	lines := strings.Split(string(data), "\n")
	nextIndex := 0
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#~") {
			lines[i] = ""
			continue
		}
		switch classifyPoLine(normalizePoSeparator(line)) {
		case poLineUnknown:
			return false
		case poLineMsgidPlural:
			nextIndex = 0
		case poLineMsgstrN:
			// The parser stores forms by index, losing declaration order.
			if !strings.HasPrefix(line, "msgstr["+strconv.Itoa(nextIndex)+"]") {
				return true
			}
			nextIndex++
		}
	}
	// Normalize adjacent literals before checking for unterminated strings.
	po, err := parsePotEntries([]byte(strings.Join(lines, "\n")))
	return err != nil || hasInvalidEntries(po)
}

func hasInvalidEntries(po *GettextPO) bool {
	// Unlike entryKey, gettext distinguishes absent and empty contexts
	// and uses the singular msgid alone within a context.
	type identity struct {
		context, id string
		hasContext  bool
	}
	seen := make(map[identity]bool)
	forms := pluralCount(po.GetMeta("Plural-Forms"))
	for _, entry := range po.Entries {
		key := identity{id: entry.MsgID}
		if entry.MsgCtxt != nil {
			key.context, key.hasContext = *entry.MsgCtxt, true
		}
		if seen[key] || (forms > 0 && entry.MsgIDPlural != "" && len(entry.MsgStr) != forms) {
			return true
		}
		if !entry.Fuzzy && (hasFormatConflict(&entry) || hasNewlineConflict(&entry)) {
			return true
		}
		seen[key] = true
	}
	return false
}

func hasNewlineConflict(entry *GettextEntry) bool {
	// msgfmt skips the whole entry when the first translation is empty.
	if entry.MsgStrSingle() == "" {
		return false
	}
	// A literal backslash followed by n is not a line break.
	source := poUnescape(entry.MsgID)
	conflicts := func(value string) bool {
		target := poUnescape(value)
		return strings.HasPrefix(source, "\n") != strings.HasPrefix(target, "\n") ||
			strings.HasSuffix(source, "\n") != strings.HasSuffix(target, "\n")
	}
	if entry.MsgIDPlural != "" && conflicts(entry.MsgIDPlural) {
		return true
	}
	for _, translation := range entry.MsgStr {
		if conflicts(translation) {
			return true
		}
	}
	return false
}

func pluralCount(header string) int {
	for _, clause := range strings.Split(header, ";") {
		parts := strings.SplitN(clause, "=", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) == "nplurals" {
			if count, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
				return count
			}
		}
	}
	return 0
}
