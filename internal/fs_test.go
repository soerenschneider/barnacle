package internal

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCopyAndRemove(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	src := filepath.Join(srcDir, "movie.mkv")
	dst := filepath.Join(dstDir, "movie.mkv")
	writeFile(t, src, "content")
	//nolint:gosec // G302: deliberately differs from os.CreateTemp's 0600 to verify permissions are preserved
	if err := os.Chmod(src, 0o640); err != nil {
		t.Fatal(err)
	}
	mtime := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(src, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	if err := copyAndRemove(src, dst); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("expected source to be removed")
	}
	data, err := os.ReadFile(dst) //nolint:gosec // G304: dst is located in t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "content" {
		t.Errorf("unexpected content %q", data)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("expected permissions 0640, got %v", info.Mode().Perm())
	}
	if !info.ModTime().Equal(mtime) {
		t.Errorf("expected mtime %v, got %v", mtime, info.ModTime())
	}

	entries, err := os.ReadDir(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("expected no temporary files to be left behind, got %v", entries)
	}
}

func TestCopyAndRemove_KeepsSourceOnFailure(t *testing.T) {
	src := filepath.Join(t.TempDir(), "movie.mkv")
	writeFile(t, src, "content")

	dst := filepath.Join(t.TempDir(), "does-not-exist", "movie.mkv")
	if err := copyAndRemove(src, dst); err == nil {
		t.Fatal("expected error")
	}

	if _, err := os.Stat(src); err != nil {
		t.Errorf("expected source to be kept: %v", err)
	}
}

func TestRelocateNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mkv")
	dst := filepath.Join(dir, "a", "b", "dst.mkv")
	if err := os.WriteFile(src, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	created, err := Relocate(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if created != filepath.Dir(dst) {
		t.Errorf("expected created dir %s, got %q", filepath.Dir(dst), created)
	}

	if err = os.WriteFile(src, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Relocate(src, dst); err == nil {
		t.Fatal("expected an error when the destination exists")
	}
	if data, _ := os.ReadFile(dst); string(data) != "new" { //nolint:gosec // test file
		t.Errorf("destination was overwritten: %q", data)
	}
}
