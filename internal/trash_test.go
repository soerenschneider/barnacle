package internal

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTrashFile(t *testing.T) {
	lootDir := t.TempDir()
	trashDir := t.TempDir()
	now := time.Now().Truncate(time.Second)

	src := filepath.Join(lootDir, "some.release", "sample.txt")
	writeFile(t, src, "a")
	past := now.Add(-1000 * time.Hour)
	if err := os.Chtimes(src, past, past); err != nil {
		t.Fatal(err)
	}

	dest, err := trashFile(src, lootDir, trashDir, now)
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(trashDir, "some.release", "sample.txt")
	if dest != want {
		t.Errorf("expected %s, got %s", want, dest)
	}
	if _, statErr := os.Stat(src); !os.IsNotExist(statErr) {
		t.Error("expected source file to be gone")
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(now) {
		t.Errorf("expected mtime to be reset to %v, got %v", now, info.ModTime())
	}

	// trashing a file with the same name must not overwrite the existing trashed file
	writeFile(t, src, "b")
	dest2, err := trashFile(src, lootDir, trashDir, now)
	if err != nil {
		t.Fatal(err)
	}
	want2 := filepath.Join(trashDir, "some.release", "sample.1.txt")
	if dest2 != want2 {
		t.Errorf("expected %s, got %s", want2, dest2)
	}
	if data, _ := os.ReadFile(dest); string(data) != "a" { //nolint:gosec // G304: dest is located in t.TempDir()
		t.Error("existing trashed file was overwritten")
	}
}

func TestPurgeTrashAndStats(t *testing.T) {
	trashDir := t.TempDir()
	now := time.Now()

	oldFile := filepath.Join(trashDir, "old", "old.nfo")
	newFile := filepath.Join(trashDir, "new", "new.nfo")
	writeFile(t, oldFile, "old")
	writeFile(t, newFile, "new!")

	old := now.Add(-91 * 24 * time.Hour)
	if err := os.Chtimes(oldFile, old, old); err != nil {
		t.Fatal(err)
	}

	purged, err := purgeTrash(trashDir, 90*24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(purged) != 1 || purged[0] != oldFile {
		t.Errorf("expected only %s to be purged, got %v", oldFile, purged)
	}
	if _, statErr := os.Stat(newFile); statErr != nil {
		t.Errorf("expected %s to be kept: %v", newFile, statErr)
	}

	stats, err := getTrashStats(trashDir)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != 1 || stats.Bytes != 4 {
		t.Errorf("unexpected stats: %+v", stats)
	}
}
