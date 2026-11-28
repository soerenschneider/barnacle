package internal

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/media"
	"github.com/soerenschneider/barnacle/internal/model"
)

func GetNormalizedLibraryItems(basedir string) (map[string]string, error) {
	movies, err := getSubdirs(basedir)
	if err != nil {
		return nil, err
	}

	return media.NormalizeDirNames(movies), nil
}

func computeShowDestination(library string, fileInfo *model.FileInfo) (string, error) {
	shows, err := GetNormalizedLibraryItems(library)
	if err != nil {
		return "", err
	}

	showsDir, err := matchExistingDirFromLibrary(fileInfo, library, shows)
	if err != nil {
		return "", err
	}

	if fileInfo.Metadata.Video == nil {
		return "", errors.New("no video metadata")
	}

	if fileInfo.Metadata.Video.Season == 0 {
		return "", errors.New("invalid show metadata, season missing")
	}

	return path.Join(showsDir, fileInfo.Metadata.Video.GetFormattedSeason(), fileInfo.Name), nil
}

func computeMovieDestination(library string, fileInfo *model.FileInfo) (string, error) {
	movies, err := GetNormalizedLibraryItems(library)
	if err != nil {
		return "", err
	}

	moviesDir, err := matchExistingDirFromLibrary(fileInfo, library, movies)
	if err != nil {
		return "", err
	}

	return path.Join(moviesDir, fileInfo.Name), nil
}

func getSubdirs(parent string) ([]string, error) {
	if parent == "" {
		return nil, errors.New("parent directory is empty")
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil, err
	}

	dirs := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}

	return dirs, nil
}

type MediaCategorizer interface {
	DetectMediaInfo(ctx context.Context, filePath string) (model.MediaType, model.MediaMetadata)
}

// walkDepth defines whether walkDirectory descends into subdirectories.
type walkDepth int

const (
	// Only the files directly in the walked directory are considered.
	walkTopLevelOnly walkDepth = iota
	// All files in the walked directory and its subdirectories are considered.
	walkRecursive
)

func walkDirectory(
	ctx context.Context,
	root string,
	depth walkDepth,
	categorizer MediaCategorizer,
) (*model.DirectoryContent, error) {
	recursive := depth == walkRecursive
	res := &model.DirectoryContent{
		Path:          root,
		IsTopLevelDir: !recursive,
		SizeInfo: model.SizeInformation{
			AbsoluteSizeByContent: make(map[model.MediaType]int64),
			AbsoluteSizeByFile:    make(map[string]int64),
		},
		Files:            []*model.FileInfo{},
		FilesByMediaType: make(map[model.MediaType][]string),
	}

	err := filepath.WalkDir(root, func(filePath string, d fs.DirEntry, walkErr error) error {
		// Entries that can not be read are skipped, they must not prevent processing the rest of the directory.
		if walkErr != nil {
			log.Warn().Err(walkErr).Str("path", filePath).Msg("Skipping unreadable entry")
			return nil
		}

		if d.IsDir() {
			if !recursive && filePath != root {
				return filepath.SkipDir
			}
			return nil
		}

		info, infoErr := d.Info()
		if infoErr != nil {
			log.Warn().Err(infoErr).Str("path", filePath).Msg("Skipping file, can not read file info")
			return nil
		}

		size := info.Size()
		mt, metadata := categorizer.DetectMediaInfo(ctx, filePath)

		res.Files = append(res.Files, model.NewFileInfo(filePath, mt, metadata))
		res.FilesByMediaType[mt] = append(res.FilesByMediaType[mt], filePath)

		res.SizeInfo.AbsoluteSizeByContent[mt] += size
		res.SizeInfo.AbsoluteSizeByFile[filePath] = size
		res.SizeInfo.TotalSize += size

		return nil
	})
	if err != nil {
		return nil, err
	}

	return res, nil
}

func matchExistingDirFromLibrary(
	fileInfo *model.FileInfo,
	baseDir string,
	existingMedia map[string]string,
) (string, error) {
	metadata := fileInfo.Metadata.Video
	if metadata == nil {
		return "", errors.New("no metadata available")
	}

	match, confidence, err := media.MatchLibraryItems(*metadata, existingMedia)
	if err != nil {
		if !errors.Is(err, model.ErrNoMatch) {
			return "", err
		}
		log.Info().Str("title", metadata.Title).Msg("No match found in library")
	}

	directoryName := metadata.GetDirectoryName()
	// if we are going to create a new directory, make sure it doesn't contain problematic characters
	directoryName = media.SanitizeName(directoryName)
	if match != "" && confidence > media.MinConfidence && err == nil {
		log.Info().Msgf("Found match for %s: %s (%f)", fileInfo.Name, match, confidence)
		directoryName = match
		return path.Join(baseDir, directoryName), nil
	}

	log.Warn().Str("dest", path.Join(baseDir, directoryName)).Str("for", fileInfo.Name).Msgf("Creating new dir")
	return path.Join(baseDir, directoryName), nil
}
