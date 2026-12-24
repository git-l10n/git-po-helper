package util

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	log "github.com/sirupsen/logrus"
)

func readableMailmap(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// Git silently accepts missing sources and echoes unmatched contacts unchanged.
// Check availability separately, leaving parsing and precedence to Git.
func hasTeamMailmap(root string, bare bool) bool {
	path := filepath.Join(root, ".mailmap")
	if !bare {
		// Git does not follow a symlink for the worktree's .mailmap.
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && readableMailmap(path) {
			return true
		}
	}
	file, err := exec.Command("git", "config", "--path", "--get", "mailmap.file").Output()
	if err == nil {
		path = strings.TrimSuffix(string(file), "\n")
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if readableMailmap(path) {
			return true
		}
	}
	blob, err := exec.Command("git", "config", "--get", "mailmap.blob").Output()
	if exit, ok := err.(*exec.ExitError); bare && ok && exit.ExitCode() == 1 {
		// Only an unset mailmap.blob gets Git's default in a bare repo.
		blob = []byte("HEAD:.mailmap")
	} else if err != nil {
		return false
	}
	kind, err := exec.Command("git", "cat-file", "-t", "--", strings.TrimSuffix(string(blob), "\n")).Output()
	return err == nil && string(kind) == "blob\n"
}

func mailmapGitError(command string, err error) error {
	if exit, ok := err.(*exec.ExitError); ok {
		if detail := strings.TrimSpace(string(exit.Stderr)); detail != "" {
			return fmt.Errorf("git %s failed: %w: %s", command, err, detail)
		}
	}
	return fmt.Errorf("git %s failed: %w", command, err)
}

// Ask Git for the repository mode and path back to the worktree root in
// the same environment that check-mailmap will use.
func teamMailmapLocation() (root string, bare, exported bool, err error) {
	probe := exec.Command("git", "rev-parse", "--is-bare-repository", "--show-cdup")
	probe.Env = append(os.Environ(), "LC_ALL=C")
	mode, err := probe.Output()
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		// Do not treat a broken explicit repository or a trust error as an export.
		if ok && os.Getenv("GIT_DIR") == "" && strings.HasPrefix(string(exit.Stderr), "fatal: not a git repository") {
			return "", false, true, nil
		}
		return "", false, false, mailmapGitError("rev-parse", err)
	}
	fields := strings.SplitN(string(mode), "\n", 2)
	if len(fields) == 2 {
		root = strings.TrimSuffix(fields[1], "\n")
	}
	return root, fields[0] == "true", false, nil
}

func mapTeamContacts(contacts []string) ([]string, error) {
	root, bare, exported, err := teamMailmapLocation()
	if err != nil {
		return nil, err
	}
	if !hasTeamMailmap(root, bare) {
		return nil, fmt.Errorf("no usable mailmap found (.mailmap, mailmap.file or mailmap.blob)")
	}
	var args []string
	if exported {
		// check-mailmap requires a repository. Keep all Git metadata outside
		// the exported tree and let Git read its .mailmap as usual.
		dir, err := os.MkdirTemp("", "git-po-helper-mailmap-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		initRepo := isolatedMailmapGit(dir, "init", "--bare", "--template=")
		if _, err := initRepo.Output(); err != nil {
			return nil, mailmapGitError("init", err)
		}
		args = []string{"--git-dir=" + dir, "--work-tree=."}
	}
	cmd := exec.Command("git", append(args, "check-mailmap", "--stdin")...)
	return readTeamContacts(cmd, contacts)
}

func isolatedMailmapGit(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	return cmd
}

func mapBaseContacts(data []byte, contacts []string) ([]string, error) {
	dir, err := os.MkdirTemp("", "git-po-helper-mailmap-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := isolatedMailmapGit(dir, "init", "--template=").Run(); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, ".mailmap"), data, 0600); err != nil {
		return nil, err
	}
	return readTeamContacts(isolatedMailmapGit(dir, "check-mailmap", "--stdin"), contacts)
}

func readTeamContacts(cmd *exec.Cmd, contacts []string) ([]string, error) {
	var mapped []string
	err := runMailmapGit("check-mailmap", cmd, contacts, func(line string) error {
		if !validMappedContact(line) {
			return fmt.Errorf("invalid contact from git check-mailmap")
		}
		mapped = append(mapped, line)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return mapped, nil
}

func validMappedContact(contact string) bool {
	// Git can omit the name or return a local address. Check the record
	// structure here and leave email policy to the original identity checks.
	open := strings.IndexByte(contact, '<')
	if open < 0 || !strings.HasSuffix(contact, ">") || (open > 0 && contact[open-1] != ' ') {
		return false
	}
	address := contact[open+1 : len(contact)-1]
	return strings.TrimSpace(address) != "" && !strings.ContainsAny(contact[:open], ">\x00\r\n") &&
		!strings.ContainsAny(address, "<>\x00\r\n")
}

func runMailmapGit(name string, cmd *exec.Cmd, input []string, consume func(string) error) error {
	// Keep Git's diagnostic prefixes predictable. Trace and Trace2 also
	// write to stderr, but their output must not become mailmap warnings.
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C")
	cmd.Stdin = strings.NewReader(strings.Join(input, "\n") + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var diagnostics []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "error:"), strings.HasPrefix(line, "warning:"), strings.HasPrefix(line, "fatal:"):
			// git log may read the same mailmap source twice.
			if !seen[line] {
				diagnostics = append(diagnostics, line)
				seen[line] = true
			}
		case line != "":
			fmt.Fprintln(os.Stderr, line)
		}
	}
	detail := strings.Join(diagnostics, "\n")
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			exit.Stderr = []byte(detail)
		}
		return mailmapGitError(name, err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(input) {
		err = fmt.Errorf("git %s returned %d records, expected %d", name, len(lines), len(input))
	} else {
		for _, line := range lines {
			if err = consume(line); err != nil {
				break
			}
		}
	}
	if detail != "" {
		if err != nil {
			return fmt.Errorf("%w: %s", err, diagnosticLine(detail))
		}
		// Git can report an unreadable source and still use the other sources.
		log.Warnf("git %s: %s", name, diagnosticLine(detail))
	}
	return err
}
