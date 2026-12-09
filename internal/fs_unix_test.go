//go:build unix

package internal

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// New dirs must follow the umask, so group-writable libraries (umask 0002) stay group-writable. The umask is process
// wide, so these tests must not run in parallel.
func TestNewDirsFollowUmask(t *testing.T) {
	old := syscall.Umask(0o002)
	t.Cleanup(func() { syscall.Umask(old) })

	assertMode := func(t *testing.T, dir string) {
		t.Helper()
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o775 {
			t.Errorf("expected %s to be created with 0775, got %v", dir, got)
		}
	}

	newSrc := func(t *testing.T, dir string) string {
		t.Helper()
		src := filepath.Join(dir, "movie.mkv")
		writeFile(t, src, "content")
		return src
	}

	t.Run("moveFile into new dir", func(t *testing.T) {
		dir := t.TempDir()
		dest := filepath.Join(dir, "Movies", "Foo (2020)") + string(filepath.Separator)
		if _, _, err := moveFile(newSrc(t, dir), dest); err != nil {
			t.Fatal(err)
		}
		assertMode(t, filepath.Join(dir, "Movies"))
		assertMode(t, filepath.Join(dir, "Movies", "Foo (2020)"))
	})

	t.Run("moveFile to new file path", func(t *testing.T) {
		dir := t.TempDir()
		dest := filepath.Join(dir, "Movies", "foo.mkv")
		if _, _, err := moveFile(newSrc(t, dir), dest); err != nil {
			t.Fatal(err)
		}
		assertMode(t, filepath.Join(dir, "Movies"))
	})

	t.Run("Relocate", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "a", "b", "movie.mkv")
		if _, err := Relocate(newSrc(t, dir), dst); err != nil {
			t.Fatal(err)
		}
		assertMode(t, filepath.Join(dir, "a"))
		assertMode(t, filepath.Join(dir, "a", "b"))
	})

	t.Run("trashFile", func(t *testing.T) {
		loot := t.TempDir()
		trash := filepath.Join(t.TempDir(), "trash")
		if err := os.MkdirAll(filepath.Join(loot, "sub"), 0o750); err != nil {
			t.Fatal(err)
		}
		if _, err := trashFile(newSrc(t, filepath.Join(loot, "sub")), loot, trash, time.Now()); err != nil {
			t.Fatal(err)
		}
		assertMode(t, trash)
		assertMode(t, filepath.Join(trash, "sub"))
	})
}
