// Package internal implements planning and applying the changes that sort downloaded media into the libraries.
package internal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/rs/zerolog/log"
	"go.uber.org/multierr"

	"github.com/soerenschneider/barnacle/internal/audit"
	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/lock"
	"github.com/soerenschneider/barnacle/internal/media"
	"github.com/soerenschneider/barnacle/internal/metrics"
	"github.com/soerenschneider/barnacle/internal/model"
)

type Audit interface {
	AddDirCreated(dir string)
	AddFilesMoved(move audit.FileMove)
	AddFilesDeleted(file string)
	AddFilesTrashed(move audit.FileMove)
	AddError(err error)
	IsEmpty() bool
	WriteToFile(fileName string) error
	IsAuditIdentical(lastAuditFile string) bool
}

const (
	hoursPerDay = 24
	percent     = 100
	// Movie files at or below this size, in percent of the largest file of a download, are considered extras
	// (samples, trailers) and deleted.
	minMovieSizePercent = 5
)

type App struct {
	config           *config.Config
	mediaCategorizer MediaCategorizer
}

func NewApp(cfg *config.Config, mediaCategorizer *media.MediaCategorizer) (*App, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	if mediaCategorizer == nil {
		return nil, errors.New("media categorizer is nil")
	}

	return &App{
		config:           cfg,
		mediaCategorizer: mediaCategorizer,
	}, nil
}

// AcquireLock prevents concurrent runs that modify the loot dir. The returned lock must be released by the caller.
func (a *App) AcquireLock() (*lock.Lock, error) {
	return lock.Acquire(a.config.GetLockFile())
}

func (a *App) Apply(snapshots *model.Snapshots) error {
	if a.config.DryRun {
		if a.config.TrashDir != "" {
			return a.updateTrashMetrics()
		}
		return nil
	}

	var auditLog Audit
	if a.config.AuditFileEnabled {
		auditLog = audit.NewSimpleAudit()
	} else {
		auditLog = &audit.DisabledAudit{}
		log.Warn().Msg("Auditing is disabled")
	}

	var errs error
	for _, union := range snapshots.Snapshots {
		if err := a.ApplyChangesWithAudit(union.PlannedChanges, auditLog); err != nil {
			errs = multierr.Append(errs, err)
			log.Error().Err(err).Str("dir", union.Content.Path).Msg("Error applying changes")
		}
	}

	if a.config.TrashDir != "" {
		if err := a.maintainTrash(auditLog); err != nil {
			errs = multierr.Append(errs, err)
		}
	}

	if err := a.writeAuditFile(auditLog); err != nil {
		errs = multierr.Append(errs, fmt.Errorf("failed to write audit log: %w", err))
	}

	log.Info().Msg("Deleting empty dirs")
	if err := deleteEmptyDirs(a.config.LootDir); err != nil {
		errs = multierr.Append(errs, fmt.Errorf("failed to delete empty directories: %w", err))
	}

	return errs
}

// WriteMetrics persists the metrics of this run to the configured metrics file. As barnacle is a short-lived process,
// the metrics can not be scraped directly but are picked up by node_exporter's textfile collector.
func (a *App) WriteMetrics(runErr error) error {
	if a.config.MetricsFile == "" {
		return nil
	}

	metrics.LastRunTimestamp.SetToCurrentTime()
	metrics.Errors.Set(float64(len(multierr.Errors(runErr))))
	if runErr == nil {
		metrics.LastRunSuccess.Set(1)
	} else {
		metrics.LastRunSuccess.Set(0)
	}

	if err := metrics.WriteToFile(a.config.MetricsFile); err != nil {
		return fmt.Errorf("failed to write metrics file %s: %w", a.config.MetricsFile, err)
	}

	log.Debug().Str("file", a.config.MetricsFile).Msg("Wrote metrics")
	return nil
}

func (a *App) Plan(ctx context.Context) (*model.Snapshots, error) {
	var lootDirs []*model.DirectoryContent

	topLevelDirContent, err := walkDirectory(ctx, a.config.LootDir, walkTopLevelOnly, a.mediaCategorizer)
	if err != nil {
		return nil, err
	}
	lootDirs = append(lootDirs, topLevelDirContent)

	subdirs, err := getSubdirs(a.config.LootDir)
	if err != nil {
		return nil, err
	}
	for _, dir := range subdirs {
		nestedDirContent, walkErr := walkDirectory(ctx, filepath.Join(a.config.LootDir, dir), walkRecursive,
			a.mediaCategorizer)
		if walkErr != nil {
			return nil, walkErr
		}
		lootDirs = append(lootDirs, nestedDirContent)
	}

	snapshots := make([]*model.DirectorySnapshot, 0, len(lootDirs))
	for _, dir := range lootDirs {
		media.MatchSubtitles(dir)
		union := &model.DirectorySnapshot{Content: dir}
		union.PlannedChanges = a.PlanChanges(dir)
		snapshots = append(snapshots, union)

		fmt.Println(union)
	}

	return &model.Snapshots{
		Version:     PlanFormatVersion,
		ToolVersion: BuildVersion,
		CreatedAt:   time.Now(),
		Snapshots:   snapshots,
	}, nil
}

func (a *App) ComputeDestination(fileInfo *model.FileInfo) (string, error) {
	return ComputeDestination(a.config, fileInfo)
}

// ComputeDestination returns where a file of the given media type and metadata belongs in the library, reusing an
// existing library directory if it matches closely enough. It does not need an App, so other subcommands can use the
// same naming rules as a run.
func ComputeDestination(cfg *config.Config, fileInfo *model.FileInfo) (string, error) {
	switch fileInfo.GuessedMediaType {
	case model.MediaTypeShows:
		return computeShowDestination(cfg.TVShowsBaseDir, fileInfo)
	case model.MediaTypeMovies:
		return computeMovieDestination(cfg.MoviesBaseDir, fileInfo)
	case model.MediaTypeEbooks:
		return cfg.EbooksBaseDir, nil
	default:
		return "", nil
	}
}

func (a *App) PlanChanges(content *model.DirectoryContent) *model.PlannedChanges {
	mainType, _ := content.SizeInfo.GetMainType()
	plannedChanges := &model.PlannedChanges{}

	// A download containing filtered content is removed as a whole, including its nfo files, screenshots etc.
	if !content.IsTopLevelDir && slices.ContainsFunc(content.Files, isFiltered) {
		for _, file := range content.Files {
			a.planFilteredRemoval(plannedChanges, file.FullPath)
		}
		return plannedChanges
	}

	var filtered []string
	for _, file := range content.Files {
		if file.GuessedMediaType == model.MediaTypeFiltered {
			filtered = append(filtered, file.FullPath)
			continue
		}
		a.planFile(plannedChanges, content, file, mainType)
	}

	// Match subtitles for dirs
	if content.IsTopLevelDir ||
		(mainType == model.MediaTypeShows || mainType == model.MediaTypeMovies) {
		matchedSubtitles := media.MatchSubtitles(content)

		pc, err := addMatchedSubtitles(plannedChanges, matchedSubtitles)
		if err != nil {
			log.Error().
				Err(err).
				Str("dir", content.Path).
				Msg("Error planning move for subtitles")
		} else {
			plannedChanges = pc
		}
	}

	// If nothing in a download was recognized, the categorization might have failed. Instead of deleting its content,
	// keep it in the trash for a while. Files directly in the loot dir have no surrounding download to judge by.
	if a.config.TrashDir != "" && (content.IsTopLevelDir || len(plannedChanges.FilesToMove) == 0) {
		plannedChanges.TrashDeletions()
	}

	// planned after converting deletions, as filtered content has its own configured action
	for _, file := range filtered {
		a.planFilteredRemoval(plannedChanges, file)
	}

	return plannedChanges
}

func isFiltered(file *model.FileInfo) bool {
	return file.GuessedMediaType == model.MediaTypeFiltered
}

func addMatchedSubtitles(
	plannedChanges *model.PlannedChanges,
	matchedSubtitles map[string]string,
) (*model.PlannedChanges, error) {
	// Match subtitles for dirs
	ret := plannedChanges.DeepCopy()

	var errs error
	for subtitle, associatedFile := range matchedSubtitles {
		plannedMove, err := ret.GetPlannedMove(associatedFile)
		if err != nil {
			errs = multierr.Append(errs, fmt.Errorf("error getting planned move for %s: %w", subtitle, err))
			continue
		}

		plannedMove = path.Join(plannedMove, media.AdaptSubtitleName(associatedFile, subtitle))
		if err = ret.MoveFile(subtitle, plannedMove); err != nil {
			log.Error().Err(err).Msgf("Error planning move for %s", subtitle)
		}
	}

	return ret, errs
}

func (a *App) ApplyChangesWithAudit(changes *model.PlannedChanges, auditLog Audit) error {
	var errs error

	// FILE MOVE OPERATIONS
	for from, to := range changes.FilesToMove {
		finalDest, createdDir, err := moveFile(from, to)

		if err != nil {
			errs = multierr.Append(errs, fmt.Errorf("failed to move %s to %s: %w", from, to, err))
			auditLog.AddError(fmt.Errorf("failed to move %s to %s: %w", from, to, err))
		} else {
			if createdDir != "" {
				auditLog.AddDirCreated(createdDir)
			}

			auditLog.AddFilesMoved(audit.FileMove{
				From: from,
				To:   finalDest,
			})
		}
	}

	// FILE TRASH OPERATIONS
	filesToDelete := slices.Clone(changes.FilesToDelete)
	for _, file := range changes.FilesToTrash {
		if a.config.TrashDir == "" {
			log.Warn().Str("file", file).Msg("No trash directory configured, deleting file instead")
			filesToDelete = append(filesToDelete, file)
			continue
		}

		dest, err := trashFile(file, a.config.LootDir, a.config.TrashDir, time.Now())
		if dest != "" {
			metrics.TrashedFiles.Inc()
			auditLog.AddFilesTrashed(audit.FileMove{From: file, To: dest})
		}
		if err != nil {
			errs = multierr.Append(errs, fmt.Errorf("failed to move file %s to trash: %w", file, err))
			auditLog.AddError(fmt.Errorf("failed to move file %s to trash: %w", file, err))
		}
	}

	// FILE DELETE OPERATIONS
	for _, file := range filesToDelete {
		if err := os.Remove(file); err != nil {
			errs = multierr.Append(errs, fmt.Errorf("failed to delete file %s: %w", file, err))
			auditLog.AddError(fmt.Errorf("failed to delete file %s: %w", file, err))
		} else {
			auditLog.AddFilesDeleted(file)
		}
	}

	return errs
}

// maintainTrash deletes trashed files that exceeded the configured retention and updates the trash metrics.
func (a *App) maintainTrash(auditLog Audit) error {
	var errs error

	retention := time.Duration(a.config.TrashRetentionDays) * hoursPerDay * time.Hour
	purged, purgeErr := purgeTrash(a.config.TrashDir, retention, time.Now())
	if purgeErr != nil {
		errs = multierr.Append(errs, fmt.Errorf("failed to purge trashed files: %w", purgeErr))
		auditLog.AddError(purgeErr)
	}
	for _, file := range purged {
		auditLog.AddFilesDeleted(file)
	}
	metrics.TrashPurgedFiles.Set(float64(len(purged)))

	if err := deleteEmptyDirs(a.config.TrashDir); err != nil {
		errs = multierr.Append(errs, fmt.Errorf("failed to delete empty trash directories: %w", err))
	}

	return multierr.Append(errs, a.updateTrashMetrics())
}

func (a *App) updateTrashMetrics() error {
	stats, err := getTrashStats(a.config.TrashDir)
	if err != nil {
		return fmt.Errorf("failed to gather trash stats: %w", err)
	}

	log.Info().Int("files", stats.Files).Int64("bytes", stats.Bytes).Msg("Trashed files")
	metrics.TrashFiles.Set(float64(stats.Files))
	metrics.TrashBytes.Set(float64(stats.Bytes))
	if stats.Oldest.IsZero() {
		metrics.TrashOldestFileTimestamp.Set(0)
	} else {
		metrics.TrashOldestFileTimestamp.Set(float64(stats.Oldest.Unix()))
	}

	return nil
}

func (a *App) writeAuditFile(auditLog Audit) error {
	if !a.config.AuditFileEnabled {
		return nil
	}

	mostRecentAuditFile, err := a.config.GetMostRecentAuditFile()
	if err != nil {
		log.Warn().Err(err).Msg("Failed to get most recent audit file")
		mostRecentAuditFile = ""
	}

	if mostRecentAuditFile != "" && auditLog.IsAuditIdentical(mostRecentAuditFile) {
		log.Info().Str("audit-file", mostRecentAuditFile).Msg("No changes to previous audit file, not writing audit log")
		return nil
	}

	if auditLog.IsEmpty() {
		log.Info().Str("audit-file", mostRecentAuditFile).Msg("No actions recorded in audit log, not writing")
		return nil
	}

	auditFileName := fmt.Sprintf("audit_%s.json", time.Now().Format(config.AuditLogFormat))
	auditFile := path.Join(a.config.AuditDir, auditFileName)
	return auditLog.WriteToFile(auditFile)
}

func (a *App) planFilteredRemoval(plannedChanges *model.PlannedChanges, file string) {
	if a.config.AdultContent == config.AdultContentTrash && a.config.TrashDir != "" {
		if !plannedChanges.HasTrash(file) {
			plannedChanges.FilesToTrash = append(plannedChanges.FilesToTrash, file)
		}
		return
	}

	if err := plannedChanges.DeleteFile(file); err != nil {
		log.Error().Err(err).Str("file", file).Msg("Error planning delete")
	}
}

// planFile plans the action for a single, not filtered file of a download.
func (a *App) planFile(
	plannedChanges *model.PlannedChanges,
	content *model.DirectoryContent,
	file *model.FileInfo,
	mainType model.MediaType,
) {
	switch file.GuessedMediaType {
	case model.MediaTypeUnknown, model.MediaTypeVideos:
		planDelete(plannedChanges, content, file)

	case model.MediaTypeShows:
		a.planShow(plannedChanges, content, file)

	case model.MediaTypeMovies:
		a.planMovie(plannedChanges, content, file)

	case model.MediaTypeMusic:
		planMove(plannedChanges, content, file, a.config.MusicBaseDir)

	case model.MediaTypeEbooks:
		planMove(plannedChanges, content, file, a.config.EbooksBaseDir)

	case model.MediaTypeImages:
		switch mainType {
		case model.MediaTypeShows, model.MediaTypeMovies, model.MediaTypeVideos:
			if !a.config.KeepVideoScreenshots {
				planDelete(plannedChanges, content, file)
			}
		default:
		}

	default:
	}
}

func (a *App) planShow(plannedChanges *model.PlannedChanges, content *model.DirectoryContent, file *model.FileInfo) {
	dest, err := computeShowDestination(a.config.TVShowsBaseDir, file)
	if err != nil {
		logPlanError(err, content, file, "Error computing destination")
		return
	}

	if dest != "" {
		planMove(plannedChanges, content, file, dest)
	} else {
		planDelete(plannedChanges, content, file)
	}
}

func (a *App) planMovie(plannedChanges *model.PlannedChanges, content *model.DirectoryContent, file *model.FileInfo) {
	largestFileInDir := content.LargestFile()
	var fileSizeComparedToLargestFile float64 = percent

	if largestFileInDir != nil && !content.IsTopLevelDir && largestFileInDir.AbsoluteSize > 0 {
		fileSizeComparedToLargestFile = float64(file.SizeBytes) * percent / float64(largestFileInDir.AbsoluteSize)
	}

	dest, err := computeMovieDestination(a.config.MoviesBaseDir, file)
	if err != nil {
		logPlanError(err, content, file, "Error computing destination")
		return
	}

	if dest == "" || fileSizeComparedToLargestFile <= minMovieSizePercent {
		planDelete(plannedChanges, content, file)
	} else {
		planMove(plannedChanges, content, file, dest)
	}
}

func planDelete(plannedChanges *model.PlannedChanges, content *model.DirectoryContent, file *model.FileInfo) {
	if err := plannedChanges.DeleteFile(file.FullPath); err != nil {
		logPlanError(err, content, file, "Error planning delete")
	}
}

func planMove(
	plannedChanges *model.PlannedChanges,
	content *model.DirectoryContent,
	file *model.FileInfo,
	dest string,
) {
	if err := plannedChanges.MoveFile(file.FullPath, dest); err != nil {
		logPlanError(err, content, file, "Error planning move")
	}
}

func logPlanError(err error, content *model.DirectoryContent, file *model.FileInfo, msg string) {
	log.Error().
		Err(err).
		Str("dir", content.Path).
		Str("file", file.Name).
		Msg(msg)
}

func deleteEmptyDirs(root string) error {
	// Collect all directories in order
	var dirs []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && path != root {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Iterate in reverse (deepest directories first)
	for _, dir := range slices.Backward(dirs) {
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue // Already deleted
			}
			return readErr
		}

		if len(entries) == 0 {
			log.Info().Str("dir", dir).Msg("Removing empty directory")
			if removeErr := os.Remove(dir); removeErr != nil {
				return removeErr
			}
		}
	}

	return nil
}
