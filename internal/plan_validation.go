package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/model"
)

var ErrPlanTooOld = errors.New("plan is too old")

// StaleDirectory is a directory whose content changed since the plan was created.
type StaleDirectory struct {
	Path    string
	Reasons []string
}

// ValidatePlan checks whether a previously created plan can still be applied safely. A plan that is older than maxAge
// (disabled if 0) or references files outside the loot dir is rejected as a whole. Directories whose content changed
// since the plan was created are returned as stale and removed from the returned plan.
func (a *App) ValidatePlan(
	snapshots *model.Snapshots,
	maxAge time.Duration,
	now time.Time,
) (*model.Snapshots, []StaleDirectory, error) {
	if snapshots == nil {
		return nil, nil, errors.New("plan is empty")
	}

	if maxAge > 0 {
		age := now.Sub(snapshots.CreatedAt)
		if age > maxAge {
			return nil, nil, fmt.Errorf("%w: created %s ago, maximum age is %s", ErrPlanTooOld, age.Round(time.Second), maxAge)
		}
	}

	for _, snapshot := range snapshots.Snapshots {
		if err := a.validatePathsInLootDir(snapshot); err != nil {
			return nil, nil, err
		}
	}

	valid := *snapshots
	valid.Snapshots = make([]*model.DirectorySnapshot, 0, len(snapshots.Snapshots))
	var stale []StaleDirectory
	for _, snapshot := range snapshots.Snapshots {
		if reasons := findChanges(snapshot.Content); len(reasons) > 0 {
			stale = append(stale, StaleDirectory{Path: snapshot.Content.Path, Reasons: reasons})
			continue
		}
		valid.Snapshots = append(valid.Snapshots, snapshot)
	}

	return &valid, stale, nil
}

func (a *App) validatePathsInLootDir(snapshot *model.DirectorySnapshot) error {
	if snapshot.Content == nil {
		return errors.New("plan contains a snapshot without content")
	}

	paths := []string{snapshot.Content.Path}
	for _, file := range snapshot.Content.Files {
		paths = append(paths, file.FullPath)
	}
	if changes := snapshot.PlannedChanges; changes != nil {
		for src := range changes.FilesToMove {
			paths = append(paths, src)
		}
		paths = append(paths, changes.FilesToDelete...)
		paths = append(paths, changes.FilesToTrash...)
	}

	for _, path := range paths {
		inside, err := config.IsSubPath(a.config.LootDir, path)
		if err != nil {
			return err
		}
		if !inside {
			return fmt.Errorf("plan references %s which is outside of loot dir %s", path, a.config.LootDir)
		}
	}

	return nil
}

// findChanges compares the directory content recorded in the plan with the current state on disk.
func findChanges(content *model.DirectoryContent) []string {
	var reasons []string

	known := make(map[string]struct{}, len(content.Files))
	for _, file := range content.Files {
		known[file.FullPath] = struct{}{}

		info, err := os.Stat(file.FullPath)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				reasons = append(reasons, file.FullPath+" no longer exists")
			} else {
				reasons = append(reasons, fmt.Sprintf("can not stat %s: %v", file.FullPath, err))
			}
			continue
		}

		if info.Size() != file.SizeBytes || !info.ModTime().Equal(file.ModificationTime) {
			reasons = append(reasons, file.FullPath+" has been modified")
		}
	}

	// Files directly in the loot dir are independent of each other, new ones are just not part of the plan. Within a
	// download however, new files change what the download consists of and probably mean it is still in progress.
	if content.IsTopLevelDir {
		return reasons
	}

	return append(reasons, findNewFiles(content.Path, known)...)
}

// findNewFiles returns a reason for every file in dir that is not part of known or can not be read.
func findNewFiles(dir string, known map[string]struct{}) []string {
	var reasons []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			reasons = append(reasons, fmt.Sprintf("can not read %s: %v", path, err))
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if _, ok := known[path]; !ok {
			reasons = append(reasons, path+" is new")
		}
		return nil
	})

	return reasons
}
