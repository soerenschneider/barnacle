// Package audit records the file operations performed by a run, persists them as JSON audit files and reads
// them back for review.
package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"
)

// SimpleAudit tracks only the essential file operations.
type SimpleAudit struct {
	// Seq numbers the audits of an audit dir in the order they were written, starting at 1. It is assigned by Write
	// and missing in audits written by older versions.
	Seq                int64      `json:"seq,omitempty"`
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

// maxFileAttempts limits the search for an unused audit file name, as names only have a resolution of seconds.
const maxFileAttempts = 60

// Write records the audit in a new file within dir and returns its path. It assigns the next sequence number and
// never overwrites an existing audit: if the name for the audit's timestamp is taken, e.g. by a correction made in
// the same second, the timestamp of the name is advanced by a second. Callers must hold the lock that serializes
// runs and corrections, otherwise two audits may get the same sequence number.
func (a *SimpleAudit) Write(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	seq, err := NextSeq(dir)
	if err != nil {
		return "", err
	}
	a.Seq = seq

	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal audit: %w", err)
	}

	t := a.Timestamp
	for range maxFileAttempts {
		file := filepath.Join(dir, "audit_"+t.Format(fileTimestampFormat)+".json")
		err = writeNewFile(file, data)
		if !errors.Is(err, fs.ErrExist) {
			return file, err
		}
		t = t.Add(time.Second)
	}
	return "", errors.New("could not find an unused audit file name")
}

// writeNewFile writes data to file, failing with fs.ErrExist if it exists. A file that could not be written
// completely is removed.
func writeNewFile(file string, data []byte) error {
	//nolint:gosec // G302,G304: audit files within the configured audit dir, read by operators and other processes
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if syncErr := f.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file)
	}
	return err
}

// NextSeq returns the sequence number for the next audit within dir: one more than the highest one recorded, or 1.
// Audit files that can not be read are skipped.
func NextSeq(dir string) (int64, error) {
	entries, err := LoadHistory(dir)
	if err != nil {
		return 0, err
	}
	var highest int64
	for i := range entries {
		highest = max(highest, entries[i].Audit.Seq)
	}
	return highest + 1, nil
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
