// Package cmd implements the command line interface of barnacle.
package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/soerenschneider/barnacle/internal"
	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/lock"
	"github.com/soerenschneider/barnacle/internal/media"
)

const (
	envConfigPath     = "BARNACLE_CONFIG_PATH"
	defaultConfigPath = "/etc/barnacle/config.yaml"
)

var (
	configPath     string
	flagConfigPath string
)

// rootCmd represents the base command when called without any subcommands.
var rootCmd = &cobra.Command{
	Use:   "barnacle",
	Short: "Move loot from one place to another.",
	PersistentPreRun: func(_ *cobra.Command, _ []string) {
		configPath = flagConfigPath
		if configPath == "" {
			configPath = os.Getenv(envConfigPath)
		}
		if configPath == "" {
			configPath = defaultConfigPath
		}

		setupLogger()
	},
}

func buildApp() (*internal.App, error) {
	c, err := config.LoadConfig(configPath)
	if err != nil {
		return nil, fmt.Errorf("error loading config: %w", err)
	}

	zerolog.SetGlobalLevel(logLevel(c))
	logConfig(c)

	categorizer, err := media.NewMediaCategorizer(c)
	if err != nil {
		return nil, fmt.Errorf("error creating categorizer: %w", err)
	}

	app, err := internal.NewApp(c, categorizer)
	if err != nil {
		return nil, fmt.Errorf("error creating app: %w", err)
	}

	return app, nil
}

// acquireLock makes sure no other instance modifies the loot dir concurrently. If another instance is running, no
// metrics are written to not overwrite the metrics of the running instance.
func acquireLock(app *internal.App) (func(), error) {
	l, err := app.AcquireLock()
	if err != nil {
		if errors.Is(err, lock.ErrLocked) {
			return nil, fmt.Errorf("another instance of barnacle is already running: %w", err)
		}
		return nil, err
	}

	return func() {
		if releaseErr := l.Release(); releaseErr != nil {
			log.Warn().Err(releaseErr).Msg("Could not release lock")
		}
	}, nil
}

// writeMetrics persists the metrics of the run, regardless of whether it succeeded, and returns the run's error.
func writeMetrics(app *internal.App, runErr error) error {
	if err := app.WriteMetrics(runErr); err != nil {
		log.Error().Err(err).Msg("Could not write metrics")
	}
	return runErr
}

// Execute runs the root command. Cobra has already printed the returned error.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&flagConfigPath, "config", "c", "", "Path to YAML config file")
	rootCmd.Version = fmt.Sprintf("%s (%s)", internal.BuildVersion, internal.CommitHash)
}

func setupLogger() {
	//#nosec:G115
	if term.IsTerminal(int(os.Stdout.Fd())) {
		log.Logger = log.Output(zerolog.ConsoleWriter{
			Out: os.Stderr,
			PartsExclude: []string{
				zerolog.TimestampFieldName,
			},
		})
	}
}

// logConfig logs the effective config at startup. Secrets are not logged, only whether they are set.
func logConfig(c *config.Config) {
	log.Info().
		Str("config-file", configPath).
		Str("version", internal.BuildVersion).
		Str("loot-dir", c.LootDir).
		Str("movies-dir", c.MoviesBaseDir).
		Str("shows-dir", c.TVShowsBaseDir).
		Str("music-dir", c.MusicBaseDir).
		Str("ebooks-dir", c.EbooksBaseDir).
		Str("trash-dir", c.TrashDir).
		Int("trash-retention-days", c.TrashRetentionDays).
		Bool("dry-run", c.DryRun).
		Bool("debug", c.Debug).
		Msg("Using config")

	log.Info().
		Str("audit-dir", c.AuditDir).
		Bool("audit-file-enabled", c.AuditFileEnabled).
		Str("lock-file", c.GetLockFile()).
		Str("metrics-file", c.MetricsFile).
		Str("adult-content", c.AdultContent).
		Strs("adult-keywords", c.AdultKeywords).
		Strs("adult-keywords-ignore", c.AdultKeywordsIgnore).
		Bool("keep-video-screenshots", c.KeepVideoScreenshots).
		Msg("Using processing config")

	log.Info().
		Bool("omdb-api-key-set", c.OmdbApiKey != "").
		Bool("tvdb-api-key-set", c.TvdbApiKey != "").
		Str("tvdb-api-token-file", c.TvdbApiTokenFile).
		Bool("cache-results", c.CacheExternalApis).
		Bool("preserve-api-calls", c.PreserveApiCalls).
		Msg("Using external API config")
}

func logLevel(c *config.Config) zerolog.Level {
	if c.Debug {
		return zerolog.DebugLevel
	}
	return zerolog.InfoLevel
}
