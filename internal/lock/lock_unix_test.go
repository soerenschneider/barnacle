//go:build unix

package lock

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAcquire(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "barnacle.lock")

	first, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}

	// flock locks are bound to the open file description, so a second open in the same process conflicts as well
	if _, lockErr := Acquire(path); !errors.Is(lockErr, ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", lockErr)
	}

	if err = first.Release(); err != nil {
		t.Fatal(err)
	}

	second, err := Acquire(path)
	if err != nil {
		t.Fatalf("expected lock to be acquirable after release: %v", err)
	}
	_ = second.Release()
}
