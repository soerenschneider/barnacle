package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadHistory(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"audit_20260101_100000.json": `{"timestamp":"2026-01-01T10:00:00Z","files_deleted":["a"]}`,
		"audit_20260301_100000.json": `{"timestamp":"2026-03-01T10:00:00Z","files_moved":[{"from":"x","to":"y"}]}`,
		"audit_20260201_100000.json": `not json`,
		"something_else.json":        `{}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	entries, err := LoadHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}

	want := []string{"audit_20260301_100000.json", "audit_20260201_100000.json", "audit_20260101_100000.json"}
	for i, w := range want {
		if got := filepath.Base(entries[i].File); got != w {
			t.Errorf("entry %d: expected %s, got %s", i, w, got)
		}
	}
	if entries[1].Err == nil {
		t.Error("expected parse error for invalid file")
	}
	if len(entries[0].Audit.FilesMoved) != 1 {
		t.Error("expected one moved file")
	}
}

func TestLoadHistory_MissingDir(t *testing.T) {
	if _, err := LoadHistory(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("expected error")
	}
}

func TestLoadHistory_OrdersBySeq(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		// the clock was set back between the runs
		"audit_20260301_100000.json": `{"seq":1,"timestamp":"2026-03-01T10:00:00Z"}`,
		"audit_20260201_100000.json": `{"seq":2,"timestamp":"2026-02-01T10:00:00Z"}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := LoadHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Audit.Seq != 2 || entries[1].Audit.Seq != 1 {
		t.Errorf("expected newest seq first, got %+v", entries)
	}
}
