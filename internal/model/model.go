// Package model contains the domain types shared across barnacle: media types and metadata, directory contents,
// planned changes and snapshots, and common errors.
package model

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type MediaType string

// percent converts a ratio to a percentage.
const percent = 100

const (
	// MediaTypeVideos is a video that is not known to be a movie or a show. Even though a media type 'Movies' and
	// 'Shows' is also a video, we do not know.
	MediaTypeVideos    MediaType = "videos"
	MediaTypeMovies    MediaType = "movies"
	MediaTypeShows     MediaType = "shows"
	MediaTypeSubtitles MediaType = "subtitles"
	MediaTypeMusic     MediaType = "music"
	MediaTypeImages    MediaType = "images"
	MediaTypeEbooks    MediaType = "ebooks"
	MediaTypeUnknown   MediaType = "unknown"
	// MediaTypeFiltered is content that should not end up in the library (adult content), named neutrally on purpose.
	MediaTypeFiltered MediaType = "filtered"
)

type FileInfo struct {
	Name             string        `json:"name"`
	FullPath         string        `json:"fullPath"`
	DestinationPath  string        `json:"destinationPath"`
	ModificationTime time.Time     `json:"modificationTime"`
	SizeBytes        int64         `json:"sizeBytes"`
	GuessedMediaType MediaType     `json:"guessedMediaType"`
	Metadata         MediaMetadata `json:"metadata"`
}

type MediaMetadata struct {
	Video *VideoMetadata `json:"video,omitempty"`
}

type VideoMetadata struct {
	Episode    int    `json:"episode,omitempty"`
	Season     int    `json:"season,omitempty"`
	Title      string `json:"title"`
	Year       int    `json:"year,omitempty"`
	Quality    string `json:"quality,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	Codec      string `json:"codec,omitempty"`
	Bitrate    string `json:"bitrate,omitempty"`
	// Sample is true if the video is a sample of a release rather than the release itself.
	Sample bool `json:"sample,omitempty"`
}

func (mi *VideoMetadata) MergeExternalData(other ExternalApiResponse) {
	if other.Name != "" {
		mi.Title = other.Name
	}

	if other.Year != 0 {
		mi.Year = other.Year
	}
}

func (mi *VideoMetadata) GetFormattedSeason() string {
	return fmt.Sprintf("S%02d", mi.Season)
}

// GetDirectoryName returns the title, followed by the year in parentheses if it is known.
func (mi *VideoMetadata) GetDirectoryName() string {
	if mi.Year != 0 {
		return fmt.Sprintf("%s (%d)", mi.Title, mi.Year)
	}

	return mi.Title
}

func (mi *VideoMetadata) IsTvShow() bool {
	return mi.Season != 0 && mi.Episode != 0
}

type SizeInformation struct {
	TotalSize int64 `json:"totalSize"`
	// RelativeSizeByContent map[MediaType]float64 `json:"relativeSizeByContent"`
	AbsoluteSizeByContent map[MediaType]int64 `json:"absoluteSizeByContent"`
	// RelativeSizeByFile    map[string]float64    `json:"relativeSizeByFile"`
	AbsoluteSizeByFile map[string]int64 `json:"absoluteSizeByFile"`
}

func (si *SizeInformation) GetRelativeSizeByFile() map[string]float64 {
	total := float64(si.TotalSize)
	ret := make(map[string]float64)
	if total > 0 {
		for file, size := range si.AbsoluteSizeByFile {
			ret[file] = (float64(size) / total) * percent
		}
	}

	return ret
}

func (si *SizeInformation) GetRelativeSizeByContent() map[MediaType]float64 {
	total := float64(si.TotalSize)
	ret := make(map[MediaType]float64)
	if total > 0 {
		for mt, size := range si.AbsoluteSizeByContent {
			ret[mt] = (float64(size) / total) * percent
		}
	}

	return ret
}

func (si *SizeInformation) GetMainType() (MediaType, float64) {
	var maxSize float64 = -1
	var mainType MediaType
	for contentType, size := range si.GetRelativeSizeByContent() {
		if size > maxSize {
			mainType = contentType
			maxSize = size
		}
	}

	return mainType, maxSize
}

type PlannedChanges struct {
	FilesToMove   map[string]string `json:"filesToMove,omitempty"`
	FilesToDelete []string          `json:"filesToDelete,omitempty"`
	// FilesToTrash are files that are not deleted immediately but moved to the trash directory.
	FilesToTrash []string `json:"filesToTrash,omitempty"`
}

func (p *PlannedChanges) HasDelete(file string) bool {
	return slices.Contains(p.FilesToDelete, file)
}

func (p *PlannedChanges) HasTrash(file string) bool {
	return slices.Contains(p.FilesToTrash, file)
}

// TrashDeletions converts all planned deletions to planned moves to the trash directory.
func (p *PlannedChanges) TrashDeletions() {
	p.FilesToTrash = append(p.FilesToTrash, p.FilesToDelete...)
	p.FilesToDelete = nil
}

func (p *PlannedChanges) HasMove(src, dst string) bool {
	plannedDest, ok := p.FilesToMove[src]
	return ok && plannedDest == dst
}

func (p *PlannedChanges) DeepCopy() *PlannedChanges {
	if p == nil {
		return nil
	}

	cp := &PlannedChanges{
		FilesToMove:   make(map[string]string, len(p.FilesToMove)),
		FilesToDelete: make([]string, len(p.FilesToDelete)),
		FilesToTrash:  slices.Clone(p.FilesToTrash),
	}

	// copy map
	maps.Copy(cp.FilesToMove, p.FilesToMove)

	// copy slice
	copy(cp.FilesToDelete, p.FilesToDelete)

	return cp
}

type DirectoryContent struct {
	Path  string      `json:"path"`
	Files []*FileInfo `json:"files"`

	IsTopLevelDir bool `json:"isTopLevelDir"`

	FilesByMediaType map[MediaType][]string `json:"-"`

	SizeInfo SizeInformation `json:"sizeInfo"`
}

func (p *PlannedChanges) DeleteFile(file string) error {
	if file == "" {
		return ErrInvalidArgument
	}

	if slices.Contains(p.FilesToDelete, file) {
		return errors.New("file already planned for deletion")
	}
	p.FilesToDelete = append(p.FilesToDelete, file)
	return nil
}

func (p *PlannedChanges) GetPlannedMove(from string) (string, error) {
	if from == "" {
		return "", ErrInvalidArgument
	}

	plannedDest, exists := p.FilesToMove[from]
	if !exists {
		return "", ErrNoMovePlanned
	}
	return plannedDest, nil
}

func (p *PlannedChanges) MoveFile(from, to string) error {
	if from == "" || to == "" {
		return ErrInvalidArgument
	}

	if p.FilesToMove == nil {
		p.FilesToMove = make(map[string]string)
	}

	_, exists := p.FilesToMove[from]
	if exists {
		return fmt.Errorf("file %s already planned to move", from)
	}
	p.FilesToMove[from] = to
	return nil
}

func (dc *DirectoryContent) LargestFile() *LargestFileResult {
	if dc == nil || len(dc.SizeInfo.AbsoluteSizeByFile) == 0 {
		return nil
	}

	var largestPath string
	var largestSize int64

	for file, size := range dc.SizeInfo.AbsoluteSizeByFile {
		if size > largestSize || largestPath == "" {
			largestPath = file
			largestSize = size
		}
	}

	return &LargestFileResult{
		Path:         largestPath,
		AbsoluteSize: largestSize,
		RelativeSize: dc.SizeInfo.GetRelativeSizeByFile()[largestPath],
	}
}

// humanSize formats bytes into a readable string.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}

	suffixes := []string{"KB", "MB", "GB", "TB", "PB", "EB"}
	original := n
	exp := 0
	for n >= unit && exp < len(suffixes) {
		n /= unit
		exp++
	}

	suffix := suffixes[exp-1]
	divisor := math.Pow(unit, float64(exp))
	return fmt.Sprintf("%.1f %s", float64(original)/divisor, suffix)
}

func (dc *DirectoryContent) LargestContentType() *LargestContentResult {
	if dc == nil || len(dc.SizeInfo.AbsoluteSizeByContent) == 0 {
		return nil
	}

	var largestType MediaType
	var largestSize int64

	for mt, size := range dc.SizeInfo.AbsoluteSizeByContent {
		if size > largestSize || largestType == "" {
			largestType = mt
			largestSize = size
		}
	}

	return &LargestContentResult{
		Type:         largestType,
		AbsoluteSize: largestSize,
		RelativeSize: dc.SizeInfo.GetRelativeSizeByContent()[largestType],
	}
}

type LargestFileResult struct {
	Path         string
	AbsoluteSize int64
	RelativeSize float64 // percentage (same units as RelativeSizeByFile)
}

type LargestContentResult struct {
	Type         MediaType
	AbsoluteSize int64
	RelativeSize float64 // percentage (same units as RelativeSizeByContent)
}

func NewFileInfo(filePath string, mt MediaType, metadata MediaMetadata) *FileInfo {
	ret := &FileInfo{
		Name:             filepath.Base(filePath),
		FullPath:         filePath,
		GuessedMediaType: mt,
		Metadata:         metadata,
	}

	fi, err := os.Stat(filePath)
	if err == nil {
		ret.ModificationTime = fi.ModTime()
		ret.SizeBytes = fi.Size()
	}
	return ret
}

type Snapshots struct {
	Version     string               `json:"format_version"`
	ToolVersion string               `json:"tool_version"`
	CreatedAt   time.Time            `json:"created_at"`
	Snapshots   []*DirectorySnapshot `json:"snapshots"`
}
type DirectorySnapshot struct {
	Content        *DirectoryContent `json:"content"`
	PlannedChanges *PlannedChanges   `json:"plans"`
}

func (u *DirectorySnapshot) String() string {
	var b strings.Builder

	fmt.Fprintf(&b, "DirectoryContent for %s\n", u.Content.Path)
	fmt.Fprintf(&b, "  Total size: %s (%d bytes)\n", humanSize(u.Content.SizeInfo.TotalSize), u.Content.SizeInfo.TotalSize)

	u.writeContentTypes(&b)
	u.writeFiles(&b)
	u.writePlannedChanges(&b)

	return b.String()
}

func (u *DirectorySnapshot) writeContentTypes(b *strings.Builder) {
	if len(u.Content.SizeInfo.AbsoluteSizeByContent) == 0 {
		return
	}

	fmt.Fprint(b, "  By content type:\n")

	// collect + sort keys for deterministic output
	types := slices.Sorted(maps.Keys(u.Content.SizeInfo.AbsoluteSizeByContent))

	for _, t := range types {
		abs := u.Content.SizeInfo.AbsoluteSizeByContent[t]
		rel := u.Content.SizeInfo.GetRelativeSizeByContent()[t]
		fmt.Fprintf(
			b,
			"    %-12v %8s (%6.2f%%)\n",
			t,
			humanSize(abs),
			rel,
		)
	}
}

func (u *DirectorySnapshot) writeFiles(b *strings.Builder) {
	if len(u.Content.Files) == 0 {
		return
	}

	fmt.Fprintf(b, "  Files (%d):\n", len(u.Content.Files))

	slices.SortFunc(u.Content.Files, func(x, y *FileInfo) int {
		return strings.Compare(x.Name, y.Name)
	})

	for _, f := range u.Content.Files {
		abs := u.Content.SizeInfo.AbsoluteSizeByFile[f.FullPath]
		rel := float64(abs) / float64(u.Content.SizeInfo.TotalSize)

		fmt.Fprintf(
			b,
			"    %-40s %8s (%6.2f%%)\n",
			path.Base(f.Name),
			humanSize(abs),
			rel*percent,
		)
	}
}

func (u *DirectorySnapshot) writePlannedChanges(b *strings.Builder) {
	if u.PlannedChanges == nil {
		return
	}

	if len(u.PlannedChanges.FilesToMove) > 0 {
		fmt.Fprintf(b, "  Planned moves (%d):\n", len(u.PlannedChanges.FilesToMove))

		// collect + sort keys for deterministic output
		for _, src := range slices.Sorted(maps.Keys(u.PlannedChanges.FilesToMove)) {
			dst := u.PlannedChanges.FilesToMove[src]
			fmt.Fprintf(b, "    %-40s -> %s\n", path.Base(src), dst)
		}
	}

	if len(u.PlannedChanges.FilesToDelete) > 0 {
		fmt.Fprintf(b, "  Planned deletions (%d):\n", len(u.PlannedChanges.FilesToDelete))
		files := slices.Clone(u.PlannedChanges.FilesToDelete)
		slices.Sort(files)

		for _, f := range files {
			fmt.Fprintf(b, "    %s\n", path.Base(f))
		}
	}

	if len(u.PlannedChanges.FilesToTrash) > 0 {
		fmt.Fprintf(b, "  Planned moves to trash (%d):\n", len(u.PlannedChanges.FilesToTrash))
		files := slices.Clone(u.PlannedChanges.FilesToTrash)
		slices.Sort(files)

		for _, f := range files {
			fmt.Fprintf(b, "    %s\n", path.Base(f))
		}
	}
}

type ExternalApiMetadata struct {
	Provider string
	Id       string
}

type ExternalApiResponse struct {
	Name string
	Type MediaType
	Year int

	Metadata ExternalApiMetadata
}
