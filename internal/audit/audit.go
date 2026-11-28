// Package audit records the file operations performed by a run, persists them as JSON audit files and reads
// them back for review.
package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"
)

// SimpleAudit tracks only the essential file operations.
type SimpleAudit struct {
	Version            string     `json:"version"`
	Timestamp          time.Time  `json:"timestamp"`
	DirectoriesCreated []string   `json:"directories_created"`
	FilesMoved         []FileMove `json:"files_moved"`
	FilesDeleted       []string   `json:"files_deleted"`
	FilesTrashed       []FileMove `json:"files_trashed,omitempty"`
	Errors             []string   `json:"errors"`
}

type FileMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func NewSimpleAudit() *SimpleAudit {
	return &SimpleAudit{
		Timestamp:          time.Now(),
		DirectoriesCreated: make([]string, 0),
		FilesMoved:         make([]FileMove, 0),
		FilesDeleted:       make([]string, 0),
		FilesTrashed:       make([]FileMove, 0),
		Errors:             make([]string, 0),
	}
}

func (a *SimpleAudit) WriteToFile(f string) error {
	dir := filepath.Dir(f)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal audit: %w", err)
	}

	return os.WriteFile(f, data, 0o644) //nolint:gosec // G306: audit files are read by operators and other processes
}

func (a *SimpleAudit) IsAuditIdentical(other string) bool {
	data, err := os.ReadFile(other) //nolint:gosec // G304: path of a previous audit file within the configured audit dir
	if err != nil {
		return false
	}

	otherAudit := SimpleAudit{}
	if err = json.Unmarshal(data, &otherAudit); err != nil {
		return false
	}

	return a.EqualIgnoringTimestamp(otherAudit)
}

func (a *SimpleAudit) AddDirCreated(dir string) {
	if !slices.Contains(a.DirectoriesCreated, dir) {
		a.DirectoriesCreated = append(a.DirectoriesCreated, dir)
	}
}

func (a *SimpleAudit) AddFilesMoved(move FileMove) {
	a.FilesMoved = append(a.FilesMoved, move)
}

func (a *SimpleAudit) AddFilesDeleted(file string) {
	a.FilesDeleted = append(a.FilesDeleted, file)
}

func (a *SimpleAudit) AddFilesTrashed(move FileMove) {
	a.FilesTrashed = append(a.FilesTrashed, move)
}

func (a *SimpleAudit) AddError(err error) {
	a.Errors = append(a.Errors, err.Error())
}

func (a *SimpleAudit) EqualIgnoringTimestamp(b SimpleAudit) bool {
	if a.Version != b.Version {
		return false
	}
	if !reflect.DeepEqual(a.DirectoriesCreated, b.DirectoriesCreated) {
		return false
	}
	if !reflect.DeepEqual(a.FilesMoved, b.FilesMoved) {
		return false
	}
	if !reflect.DeepEqual(a.FilesDeleted, b.FilesDeleted) {
		return false
	}
	if len(a.FilesTrashed) != 0 || len(b.FilesTrashed) != 0 {
		if !reflect.DeepEqual(a.FilesTrashed, b.FilesTrashed) {
			return false
		}
	}
	if !reflect.DeepEqual(a.Errors, b.Errors) {
		return false
	}
	return true
}

func (a *SimpleAudit) IsEmpty() bool {
	return len(a.DirectoriesCreated) == 0 && len(a.FilesMoved) == 0 && len(a.FilesDeleted) == 0 && len(a.FilesTrashed) == 0
}
