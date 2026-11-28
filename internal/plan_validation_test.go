package internal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/model"
)

// planFor creates a plan for the given directory based on its current content on disk.
func planFor(t *testing.T, dir string, topLevel bool, files ...string) *model.DirectorySnapshot {
	t.Helper()
	content := &model.DirectoryContent{Path: dir, IsTopLevelDir: topLevel}
	changes := &model.PlannedChanges{}
	for _, f := range files {
		content.Files = append(content.Files, model.NewFileInfo(f, model.MediaTypeUnknown, model.MediaMetadata{}))
		changes.FilesToTrash = append(changes.FilesToTrash, f)
	}
	return &model.DirectorySnapshot{Content: content, PlannedChanges: changes}
}

func TestApp_ValidatePlan(t *testing.T) {
	now := time.Now()

	setup := func(t *testing.T) (*App, string) {
		t.Helper()
		lootDir := t.TempDir()
		return &App{config: &config.Config{LootDir: lootDir}}, lootDir
	}

	t.Run("unchanged plan is kept", func(t *testing.T) {
		app, lootDir := setup(t)
		file := filepath.Join(lootDir, "release", "info.nfo")
		writeFile(t, file, "a")

		plan := &model.Snapshots{CreatedAt: now, Snapshots: []*model.DirectorySnapshot{planFor(t, filepath.Dir(file), false, file)}}
		got, stale, err := app.ValidatePlan(plan, time.Hour, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(stale) != 0 || len(got.Snapshots) != 1 {
			t.Errorf("expected plan to be unchanged, got stale %v", stale)
		}
	})

	t.Run("plan that is too old is rejected", func(t *testing.T) {
		app, _ := setup(t)
		plan := &model.Snapshots{CreatedAt: now.Add(-2 * time.Hour)}
		if _, _, err := app.ValidatePlan(plan, time.Hour, now); !errors.Is(err, ErrPlanTooOld) {
			t.Errorf("expected ErrPlanTooOld, got %v", err)
		}
		if _, _, err := app.ValidatePlan(plan, 0, now); err != nil {
			t.Errorf("expected age check to be disabled, got %v", err)
		}
	})

	t.Run("plan referencing files outside loot dir is rejected", func(t *testing.T) {
		app, lootDir := setup(t)
		snapshot := planFor(t, lootDir, true)
		snapshot.PlannedChanges.FilesToDelete = []string{"/etc/passwd"}

		plan := &model.Snapshots{CreatedAt: now, Snapshots: []*model.DirectorySnapshot{snapshot}}
		if _, _, err := app.ValidatePlan(plan, time.Hour, now); err == nil {
			t.Error("expected plan to be rejected")
		}
	})

	t.Run("changed, removed and new files make dir stale", func(t *testing.T) {
		app, lootDir := setup(t)
		modified := filepath.Join(lootDir, "modified", "file.mkv")
		removed := filepath.Join(lootDir, "removed", "file.mkv")
		grown := filepath.Join(lootDir, "grown", "file.mkv")
		untouched := filepath.Join(lootDir, "untouched", "file.mkv")
		for _, f := range []string{modified, removed, grown, untouched} {
			writeFile(t, f, "a")
		}

		plan := &model.Snapshots{CreatedAt: now, Snapshots: []*model.DirectorySnapshot{
			planFor(t, filepath.Dir(modified), false, modified),
			planFor(t, filepath.Dir(removed), false, removed),
			planFor(t, filepath.Dir(grown), false, grown),
			planFor(t, filepath.Dir(untouched), false, untouched),
		}}

		writeFile(t, modified, "changed")
		if err := os.Remove(removed); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(filepath.Dir(grown), "new.part"), "a")

		got, stale, err := app.ValidatePlan(plan, time.Hour, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(stale) != 3 {
			t.Errorf("expected 3 stale dirs, got %v", stale)
		}
		if len(got.Snapshots) != 1 || got.Snapshots[0].Content.Path != filepath.Dir(untouched) {
			t.Errorf("expected only untouched dir to remain, got %v", got.Snapshots)
		}
	})

	t.Run("new files in top level dir are ignored", func(t *testing.T) {
		app, lootDir := setup(t)
		file := filepath.Join(lootDir, "file.bin")
		writeFile(t, file, "a")
		plan := &model.Snapshots{CreatedAt: now, Snapshots: []*model.DirectorySnapshot{planFor(t, lootDir, true, file)}}

		writeFile(t, filepath.Join(lootDir, "other.bin"), "a")

		_, stale, err := app.ValidatePlan(plan, time.Hour, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(stale) != 0 {
			t.Errorf("expected no stale dirs, got %v", stale)
		}
	})
}
