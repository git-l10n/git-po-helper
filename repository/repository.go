// Package repository provides model for repository.
package repository

import (
	"fmt"

	"github.com/jiangxin/goconfig"
)

// Repository holds repository and error.
type Repository struct {
	repository *goconfig.Repository
	error      error
}

var theRepository Repository

// Open will try to find repository in dir.
func (v *Repository) Open(dir string) error {
	v.repository, v.error = goconfig.FindRepository(dir)
	return v.error
}

// OpenRepository will try to find repository in dir.
func OpenRepository(dir string) {
	// Only operations that need Git should fail when discovery fails.
	_ = theRepository.Open(dir)
}

// Opened returns true if a repository was successfully opened (e.g. when running inside a git worktree).
// Commands that can run without a repo (e.g. stat with explicit paths) may skip ChdirProjectRoot when !Opened().
func Opened() bool {
	return theRepository.error == nil && theRepository.repository != nil
}

// Err returns the error from the last OpenRepository call, or nil if open succeeded.
func Err() error {
	return theRepository.error
}

// RequireOpened returns the discovery error for operations that require Git.
// Call it before using repository paths to start a process: an empty Dir
// would otherwise cause the process to run in the current directory.
func RequireOpened() error {
	if !Opened() {
		if theRepository.error != nil {
			return theRepository.error
		}
		return fmt.Errorf("not in a git repository")
	}
	return nil
}

// GitDir returns the Git directory, or an empty string if unavailable.
func GitDir() string {
	if !Opened() {
		return ""
	}
	return theRepository.repository.GitDir()
}

// IsBare reports whether the repository is bare (no working tree).
func IsBare() bool {
	return Opened() && theRepository.repository.IsBare()
}

// WorkDir returns the worktree root, or an empty string if unavailable.
func WorkDir() string {
	if !Opened() {
		return ""
	}
	return theRepository.repository.WorkDir()
}

// Config returns the Git configuration, or nil if unavailable.
func Config() goconfig.GitConfig {
	if !Opened() {
		return nil
	}
	return theRepository.repository.Config()
}
