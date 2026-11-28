package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	"github.com/soerenschneider/barnacle/internal/model"
)

// applyCmd applies a previously created plan.
var applyCmd = &cobra.Command{
	Use:   "apply",
	Short: "Apply a plan",
	RunE:  Apply,
}

const defaultMaxPlanAge = 24 * time.Hour

var (
	autoApprove bool
	maxPlanAge  time.Duration
)

func Apply(_ *cobra.Command, _ []string) (err error) {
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

	if planFilePath == "" {
		return errors.New("plan-file must be set")
	}

	log.Info().Str("plan-file", planFilePath).Msg("Reading plan file from disk")
	data, err := os.ReadFile(planFilePath)
	if err != nil {
		return err
	}

	log.Info().Msg("Deserializing plan from JSON")
	var snapshots model.Snapshots
	if err = json.Unmarshal(data, &snapshots); err != nil {
		return err
	}

	plan, staleDirs, err := app.ValidatePlan(&snapshots, maxPlanAge, time.Now())
	if err != nil {
		return fmt.Errorf("refusing to apply plan: %w", err)
	}
	for _, stale := range staleDirs {
		log.Warn().
			Str("dir", stale.Path).
			Strs("reasons", stale.Reasons).
			Msg("Directory changed since plan was created, skipping it")
	}
	if len(plan.Snapshots) == 0 {
		log.Warn().Msg("Nothing left to apply, create a new plan")
		return nil
	}

	log.Info().Msg("Applying plan")

	for _, snapshot := range plan.Snapshots {
		fmt.Println(snapshot)
	}
	if !autoApprove {
		if !askConfirmation("Do you want to proceed?") {
			return nil
		}
	}
	return app.Apply(plan)
}

func askConfirmation(prompt string) bool {
	reader := bufio.NewReader(os.Stdin)

	fmt.Printf("%s (yes/no): ", prompt)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false
	}

	// Clean up the response
	response = strings.TrimSpace(strings.ToLower(response))

	// Check if response is affirmative
	return response == "yes" || response == "y"
}

func init() {
	applyCmd.Flags().BoolVarP(&autoApprove, "auto-approve", "a", false, "Apply the plan without asking for confirmation")
	applyCmd.Flags().StringVarP(&planFilePath, "plan-file", "p", "", "Path to JSON file to apply plan from")
	applyCmd.Flags().DurationVar(&maxPlanAge, "max-plan-age", defaultMaxPlanAge,
		"Refuse to apply plans older than this, 0 disables the check")
	_ = applyCmd.MarkFlagRequired("plan-file")
	rootCmd.AddCommand(applyCmd)
}
