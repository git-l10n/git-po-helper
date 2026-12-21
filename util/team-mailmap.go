package util

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func teamGitError(command string, err error) error {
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
		return "", false, false, teamGitError("rev-parse", err)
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
		initRepo := exec.Command("git", "init", "--bare", "--template=", dir)
		initRepo.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=" + os.DevNull,
		}
		if _, err := initRepo.Output(); err != nil {
			return nil, teamGitError("init", err)
		}
		args = []string{"--git-dir=" + dir, "--work-tree=."}
	}
	cmd := exec.Command("git", append(args, "check-mailmap", "--stdin")...)
	cmd.Stdin = strings.NewReader(strings.Join(contacts, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, teamGitError("check-mailmap", err)
	}
	return parseMappedContacts(string(out), len(contacts))
}

func parseMappedContacts(output string, count int) ([]string, error) {
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(lines) != count {
		return nil, fmt.Errorf("git check-mailmap returned %d contacts, expected %d", len(lines), count)
	}
	for _, line := range lines {
		if !strings.Contains(line, "<") || !strings.HasSuffix(line, ">") {
			return nil, fmt.Errorf("invalid contact from git check-mailmap")
		}
	}
	return lines, nil
}
