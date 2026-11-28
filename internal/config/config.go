// Package config defines barnacle's YAML configuration, its defaults and its validation.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"gopkg.in/yaml.v3"
)

// Number of matches of the audit file regex: the full match and the timestamp.
const auditFileRegexMatches = 2

var (
	AuditLogFormat  = "20060102_150405"
	DefaultAuditDir = "/var/lib/barnacle/audit"

	DefaultTrashRetentionDays = 90
	DefaultMetricsFile        = "/var/lib/node_exporter/barnacle.prom"
	defaultLockFileName       = ".barnacle.lock"

	AdultContentKeep   = "keep"
	AdultContentTrash  = "trash"
	AdultContentDelete = "delete"
	validation         = validator.New()
)

type Config struct {
	MoviesBaseDir string `validate:"omitempty,dir" yaml:"movies_base_dir"`

	TVShowsBaseDir string `validate:"omitempty,dir" yaml:"shows_base_dir"`

	MusicBaseDir  string `validate:"omitempty,dir" yaml:"music_base_dir"`
	EbooksBaseDir string `validate:"omitempty,dir" yaml:"ebooks_base_dir"`
	LootDir       string `validate:"dir"           yaml:"loot_dir"`

	DryRun           bool   `yaml:"dry_run"`
	AuditDir         string `yaml:"audit_dir"`
	AuditFileEnabled bool   `yaml:"audit_file_enabled"`

	OmdbApiKey        string `yaml:"omdb_api_key"`
	TvdbApiKey        string `validate:"required_with=TvdbApiTokenFile"              yaml:"tvdb_api_key"`
	CacheExternalApis bool   `yaml:"cache_results"`
	PreserveApiCalls  bool   `yaml:"preserve_api_calls"`
	TvdbApiTokenFile  string `validate:"required_with=TvdbApiKey,omitempty,filepath" yaml:"tvdb_api_token_file"`

	// TrashDir is the directory files are moved to instead of being deleted. If empty, files are deleted immediately.
	TrashDir string `yaml:"trash_dir"`
	// TrashRetentionDays is the amount of days after which files in TrashDir are deleted.
	TrashRetentionDays int `validate:"gte=1" yaml:"trash_retention_days"`

	// MetricsFile is the path of the file metrics are written to in Prometheus' text format (e.g. for the
	// node_exporter textfile collector).
	// Set to an empty string to disable writing metrics.
	MetricsFile string `validate:"omitempty,filepath" yaml:"metrics_file"`

	// AdultContent defines what happens to detected adult content: keep (no detection), trash or delete.
	AdultContent string `validate:"omitempty,oneof=keep trash delete" yaml:"adult_content"`
	// AdultKeywords are additional keywords (e.g. studio names) that identify adult content on their own.
	AdultKeywords []string `yaml:"adult_keywords"`
	// AdultKeywordsIgnore are built-in keywords that should not be used for detection.
	AdultKeywordsIgnore []string `yaml:"adult_keywords_ignore"`

	// LockFile is used to prevent concurrent runs. Defaults to a file within AuditDir.
	LockFile string `validate:"omitempty,filepath" yaml:"lock_file"`

	Debug                bool `yaml:"debug"`
	KeepVideoScreenshots bool `yaml:"keep_video_screenshots"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: path of the user-supplied config file
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) GetMostRecentAuditFile() (string, error) {
	files, err := os.ReadDir(c.AuditDir)
	if err != nil {
		return "", err
	}

	// regex to capture timestamp: audit_YYYYMMDD_HHMMSS.json
	re := regexp.MustCompile(`^audit_(\d{8}_\d{6})\.json$`)

	var latestFile string
	var latestTime time.Time

	for _, f := range files {
		if f.IsDir() {
			continue
		}

		matches := re.FindStringSubmatch(f.Name())
		if len(matches) != auditFileRegexMatches {
			continue
		}

		tsStr := matches[1]
		t, parseErr := time.Parse("20060102_150405", tsStr)
		if parseErr != nil {
			continue
		}

		if latestFile == "" || t.After(latestTime) {
			latestTime = t
			latestFile = f.Name()
		}
	}

	if latestFile == "" {
		return "", errors.New("no matching audit files found")
	}

	return filepath.Join(c.AuditDir, latestFile), nil
}

// FilterAdultContent returns true if adult content should be detected and removed from the loot dir.
func (c *Config) FilterAdultContent() bool {
	return c.AdultContent == AdultContentTrash || c.AdultContent == AdultContentDelete
}

func (c *Config) GetLockFile() string {
	if c.LockFile != "" {
		return c.LockFile
	}
	return filepath.Join(c.AuditDir, defaultLockFileName)
}

func (c *Config) Validate() error {
	if err := validation.Struct(c); err != nil {
		return err
	}

	if !isDirWritable(c.AuditDir) {
		return fmt.Errorf("audit directory %s is not writable", c.AuditDir)
	}

	if inside, err := IsSubPath(c.LootDir, c.GetLockFile()); err != nil {
		return err
	} else if inside {
		return fmt.Errorf("lock file %s must not be located within loot directory %s", c.GetLockFile(), c.LootDir)
	}

	if c.AdultContent == AdultContentTrash && c.TrashDir == "" {
		return fmt.Errorf("adult_content %q requires trash_dir to be set", AdultContentTrash)
	}

	if c.TrashDir != "" {
		inside, err := IsSubPath(c.LootDir, c.TrashDir)
		if err != nil {
			return err
		}
		if inside {
			return fmt.Errorf("trash directory %s must not be located within loot directory %s", c.TrashDir, c.LootDir)
		}

		if !isDirWritable(c.TrashDir) {
			return fmt.Errorf("trash directory %s is not writable", c.TrashDir)
		}
	}

	return nil
}

// IsSubPath returns true if path equals parent or is located within parent.
func IsSubPath(parent, path string) (bool, error) {
	absParent, err := filepath.Abs(parent)
	if err != nil {
		return false, err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}

	rel, err := filepath.Rel(absParent, absPath)
	if err != nil {
		return false, err
	}

	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))), nil
}

func isDirWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return false
	}

	tmpFile, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return false
	}
	_ = tmpFile.Close()
	_ = os.Remove(tmpFile.Name())
	return true
}

func (c *Config) UnmarshalYAML(node *yaml.Node) error {
	type Alias Config // Create an alias to avoid recursion during unmarshalling

	// Define a temporary struct with default values
	tmp := &Alias{
		AuditDir:           DefaultAuditDir,
		AuditFileEnabled:   true,
		CacheExternalApis:  true,
		TrashRetentionDays: DefaultTrashRetentionDays,
		AdultContent:       AdultContentKeep,
		MetricsFile:        DefaultMetricsFile,
	}

	// Unmarshal the yaml data into the temporary struct
	if err := node.Decode(&tmp); err != nil {
		return err
	}

	// Assign the values from the temporary struct to the original struct
	*c = Config(*tmp)
	return nil
}
