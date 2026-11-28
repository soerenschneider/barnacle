package internal

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/model"
)

// countingCategorizer records how often each file is categorized.
type countingCategorizer struct {
	calls map[string]int
}

func (c *countingCategorizer) DetectMediaInfo(_ context.Context, path string) (model.MediaType, model.MediaMetadata) {
	c.calls[path]++
	return model.MediaTypeUnknown, model.MediaMetadata{}
}

func TestApp_Plan_CategorizesEachFileOnce(t *testing.T) {
	lootDir := t.TempDir()
	files := []string{
		filepath.Join(lootDir, "loose.mkv"),
		filepath.Join(lootDir, "loose.nfo"),
		filepath.Join(lootDir, "Release", "movie.mkv"),
		filepath.Join(lootDir, "Release", "Sample", "sample.mkv"),
	}
	for _, f := range files {
		writeFile(t, f, "a")
	}

	categorizer := &countingCategorizer{calls: map[string]int{}}
	app := &App{
		config:           &config.Config{LootDir: lootDir},
		mediaCategorizer: categorizer,
	}

	if _, err := app.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if got := categorizer.calls[f]; got != 1 {
			t.Errorf("expected %s to be categorized once, got %d", f, got)
		}
	}
	if len(categorizer.calls) != len(files) {
		t.Errorf("expected only the full paths of %d files to be categorized, got %v", len(files), categorizer.calls)
	}
}
