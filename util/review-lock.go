package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock the directory inode so replacing a result does not replace its lock.
func lockReviewResults(dir string) (*os.File, error) {
	file, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	return lockReviewFile(file, syscall.LOCK_EX)
}

// Prompt agents can write the result directly and can invoke report commands
// themselves. Track them separately so a nested report can still aggregate,
// while a backfill skips the result update until the agent exits.
func lockPromptReview(dir string, nonblocking bool) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(dir, ".review-agent.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	flags := syscall.LOCK_EX
	if nonblocking {
		flags |= syscall.LOCK_NB
	}
	lock, err := lockReviewFile(file, flags)
	if nonblocking && errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, nil
	}
	return lock, err
}

func lockReviewFile(file *os.File, flags int) (*os.File, error) {
	for {
		err := syscall.Flock(int(file.Fd()), flags)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, syscall.EINTR) {
			file.Close()
			return nil, fmt.Errorf("lock %q: %w", file.Name(), err)
		}
	}
}
