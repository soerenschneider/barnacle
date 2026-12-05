package audit

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

const (
	fileTimestampFormat = "20060102_150405"

	// Number of matches of auditFileRegex: the full match and the timestamp.
	auditFileRegexMatches = 2
)

var auditFileRegex = regexp.MustCompile(`^audit_(\d{8}_\d{6})\.json$`)

// Entry is a single audit file read from disk.
type Entry struct {
	File  string
	Audit SimpleAudit
	Err   error
}

// When returns the timestamp of the audit, falling back to the timestamp encoded in the file name.
func (e Entry) When() time.Time {
	if !e.Audit.Timestamp.IsZero() {
		return e.Audit.Timestamp
	}
	matches := auditFileRegex.FindStringSubmatch(filepath.Base(e.File))
	if len(matches) == auditFileRegexMatches {
		//nolint:gosmopolitan // audit file names are generated from the local time
		t, err := time.ParseInLocation(fileTimestampFormat, matches[1], time.Local)
		if err == nil {
			return t
		}
	}
	return time.Time{}
}

// LoadHistory reads all audit files within dir and returns them sorted newest first: by sequence number if both
// audits have one, by time otherwise, as older audits and those that can not be read have none. Files that can not
// be parsed are returned with Err set rather than aborting.
func LoadHistory(dir string) ([]Entry, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("could not read audit dir: %w", err)
	}

	entries := make([]Entry, 0, len(files))
	for _, f := range files {
		if f.IsDir() || !auditFileRegex.MatchString(f.Name()) {
			continue
		}

		entry := Entry{File: filepath.Join(dir, f.Name())}
		data, readErr := os.ReadFile(entry.File)
		if readErr != nil {
			entry.Err = readErr
		} else if jsonErr := json.Unmarshal(data, &entry.Audit); jsonErr != nil {
			entry.Err = jsonErr
		}
		entries = append(entries, entry)
	}

	slices.SortStableFunc(entries, func(a, b Entry) int {
		if a.Audit.Seq > 0 && b.Audit.Seq > 0 {
			return cmp.Compare(b.Audit.Seq, a.Audit.Seq)
		}
		return b.When().Compare(a.When())
	})

	return entries, nil
}
