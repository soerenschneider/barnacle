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

func logLevel(c *config.Config) zerolog.Level {
	if c.Debug {
		return zerolog.DebugLevel
	}
	return zerolog.InfoLevel
}
