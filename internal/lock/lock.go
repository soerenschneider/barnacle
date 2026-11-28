// Package lock provides an exclusive, non-blocking inter-process lock that prevents concurrent runs.
package lock

import "errors"

var ErrLocked = errors.New("lock is held by another process")
