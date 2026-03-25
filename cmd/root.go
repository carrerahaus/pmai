package cmd

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"

	"github.com/carrerahaus/pmai/internal/config"
	"github.com/carrerahaus/pmai/internal/store"
)

var (
	db  *store.Store
	cfg *config.Config
)

var rootCmd = &cobra.Command{
	Use:   "pmai",
	Short: "AI-powered Product Manager CLI",
	Long:  "PMAI is a multi-project product management CLI powered by Google Gemini AI.",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		godotenv.Load()

		var err error
		db, err = store.New()
		if err != nil {
			return fmt.Errorf("failed to initialize store: %w", err)
		}
		cfg, err = config.Load()
		if err != nil {
			return fmt.Errorf("failed to load config: %w", err)
		}
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(projectCmd)
	rootCmd.AddCommand(taskCmd)
	rootCmd.AddCommand(sprintCmd)
	rootCmd.AddCommand(aiCmd)
	rootCmd.AddCommand(dashboardCmd)
	rootCmd.AddCommand(teamCmd)
	// sync, coordinate, simulate, chat, checkin, decision, milestone, risk, daemon
	// are registered in their own init() functions
}

func requireActiveProject() (int64, error) {
	if cfg.ActiveProject == "" {
		return 0, fmt.Errorf("no active project. Run: pmai project switch <name>")
	}
	p, err := db.GetProjectByName(cfg.ActiveProject)
	if err != nil {
		return 0, fmt.Errorf("active project %q not found: %w", cfg.ActiveProject, err)
	}
	return p.ID, nil
}
