package cmd

import (
	"encoding/json"
	"os"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

// planCmd creates a plan without applying it.
var planCmd = &cobra.Command{
	Use:   "plan",
	Short: "Run only a plan and optionally save plan to file",
	RunE:  Plan,
}

var planFilePath string

func Plan(c *cobra.Command, _ []string) error {
	app, err := buildApp()
	if err != nil {
		return err
	}

	plan, err := app.Plan(c.Context())
	if err != nil {
		return err
	}

	if planFilePath != "" {
		log.Info().Msg("Serializing plan to JSON for later use")
		serialized, marshalErr := json.Marshal(plan)
		if marshalErr != nil {
			return marshalErr
		}

		log.Info().Str("plan-file", planFilePath).Msg("Saving plan to file")
		//nolint:gosec // G306: the plan file is meant to be read by the operator
		return os.WriteFile(planFilePath, serialized, 0o644)
	}
	return nil
}

func init() {
	planCmd.Flags().StringVarP(&planFilePath, "plan-file", "p", "", "Path to JSON file to save plan to")
	rootCmd.AddCommand(planCmd)
}
