package cmd

import (
	"fmt"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Run coordination cycles on a schedule (for SSH PC / always-on server)",
	RunE: func(cmd *cobra.Command, args []string) error {
		interval, _ := cmd.Flags().GetDuration("interval")
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		p, err := db.GetProject(projectID)
		if err != nil {
			return err
		}

		color.Cyan("PMAI Daemon started")
		color.Cyan("Project: %s", p.Name)
		color.Cyan("Interval: %s", interval)
		color.Cyan("Press Ctrl+C to stop")
		fmt.Println()

		// Run immediately
		runDaemonCycle(projectID, p.Repo)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			runDaemonCycle(projectID, p.Repo)
		}

		return nil
	},
}

func runDaemonCycle(projectID int64, repo string) {
	now := time.Now()
	color.Cyan("\n━━━ Coordination Cycle at %s ━━━\n", now.Format("2006-01-02 15:04"))

	if repo != "" {
		syncRepo(projectID, repo)
		fmt.Println()
	}

	runFollowUps(projectID, now)
}

func init() {
	daemonCmd.Flags().DurationP("interval", "i", 4*time.Hour, "Interval between coordination cycles")
	rootCmd.AddCommand(daemonCmd)
}
