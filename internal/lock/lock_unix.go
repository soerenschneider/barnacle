//go:build unix

package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

type Lock struct {
	file *os.File
}

// Acquire takes an exclusive lock on the given file without blocking. If the lock is held by another process,
// ErrLocked is returned. The lock is released by the kernel when the process exits, so it can not go stale.
func Acquire(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("failed to create directory for lock file: %w", err)
	}

	//nolint:gosec // G302: lock file only holds the pid, kept readable for diagnostics; G304: user-configured path
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o640)
	if err != nil {
		return nil, fmt.Errorf("failed to open lock file: %w", err)
	}

	//#nosec:G115
	if lockErr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); lockErr != nil {
		holder, _ := os.ReadFile(path) //nolint:gosec // G304: user-configured lock path
		_ = f.Close()
		if errors.Is(lockErr, syscall.EWOULDBLOCK) {
			if len(holder) > 0 {
				return nil, fmt.Errorf("%w (pid %s)", ErrLocked, holder)
			}
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("failed to acquire lock: %w", lockErr)
	}

	// write pid for diagnostic purposes, failing to do so does not invalidate the lock
	if truncErr := f.Truncate(0); truncErr == nil {
		_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	}

	return &Lock{file: f}, nil
}

func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}

	// the lock file is deliberately not removed: deleting it would allow another process to lock a new file while a
	// third process still holds a lock on the old, unlinked one
	_ = l.file.Truncate(0)
	//#nosec:G115
	err := syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	return errors.Join(err, l.file.Close())
}
