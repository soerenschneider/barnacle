package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// runCmd plans and applies the changes in a single step.
var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run plan and apply in a single step",
	RunE:  Run,
}

func Run(cmd *cobra.Command, _ []string) (err error) {
	app, err := buildApp()
	if err != nil {
		return err
	}

	unlock, err := acquireLock(app)
	if err != nil {
		return err
	}
	defer unlock()

	defer func() {
		err = writeMetrics(app, err)
	}()

	snapshots, err := app.Plan(cmd.Context())
	if err != nil {
		return fmt.Errorf("error during planning changes: %w", err)
	}

	if err = app.Apply(snapshots); err != nil {
		return fmt.Errorf("error during applying changes: %w", err)
	}

	return nil
}

func init() {
	rootCmd.AddCommand(runCmd)
}
