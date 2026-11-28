package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"go.uber.org/multierr"
)

type TrashStats struct {
	Files  int
	Bytes  int64
	Oldest time.Time
}

// trashFile moves a file into trashDir, mirroring its path relative to lootDir. The modification time of the moved
// file is set to now so the retention is calculated based on the time the file got trashed.
// Returns the final destination of the file.
func trashFile(file, lootDir, trashDir string, now time.Time) (string, error) {
	rel, err := filepath.Rel(lootDir, file)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		rel = filepath.Base(file)
	}

	dest, err := uniqueDestination(filepath.Join(trashDir, rel))
	if err != nil {
		return "", err
	}

	//nolint:gosec // G301: keeps the permissions of the loot dir, trashed files must stay readable to be restored
	if err = os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("failed to create trash directory: %w", err)
	}

	if err = renameFile(file, dest); err != nil {
		return "", fmt.Errorf("failed to move file: %w", err)
	}

	if err = os.Chtimes(dest, now, now); err != nil {
		return dest, fmt.Errorf("failed to update modification time of trashed file %s: %w", dest, err)
	}

	return dest, nil
}

// uniqueDestination returns dest if it does not exist yet, otherwise appends a numerical suffix to the file name to
// avoid overwriting previously trashed files.
func uniqueDestination(dest string) (string, error) {
	ext := filepath.Ext(dest)
	base := strings.TrimSuffix(dest, ext)

	candidate := dest
	for i := 1; ; i++ {
		_, err := os.Lstat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("failed to stat %s: %w", candidate, err)
		}
		candidate = fmt.Sprintf("%s.%d%s", base, i, ext)
	}
}

// purgeTrash deletes all files in trashDir that have not been modified within the retention period.
// Returns the deleted files.
func purgeTrash(trashDir string, retention time.Duration, now time.Time) ([]string, error) {
	var purged []string
	var errs error

	cutoff := now.Add(-retention)
	err := filepath.WalkDir(trashDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = multierr.Append(errs, err)
			return nil
		}
		if d.IsDir() {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			errs = multierr.Append(errs, err)
			return nil
		}

		if info.ModTime().After(cutoff) {
			return nil
		}

		log.Info().Str("file", path).Time("trashed", info.ModTime()).Msg("Deleting trashed file that exceeded retention")
		//nolint:gosec // G122: operates on the user's own configured trash dir, no privilege boundary is crossed
		if removeErr := os.Remove(path); removeErr != nil {
			errs = multierr.Append(errs, fmt.Errorf("failed to delete trashed file %s: %w", path, removeErr))
			return nil
		}
		purged = append(purged, path)
		return nil
	})

	return purged, multierr.Append(errs, err)
}

func getTrashStats(trashDir string) (TrashStats, error) {
	var stats TrashStats
	err := filepath.WalkDir(trashDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}

		stats.Files++
		stats.Bytes += info.Size()
		if stats.Oldest.IsZero() || info.ModTime().Before(stats.Oldest) {
			stats.Oldest = info.ModTime()
		}
		return nil
	})

	return stats, err
}
