package cmd

import (
	"fmt"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var dashboardCmd = &cobra.Command{
	Use:     "dashboard",
	Aliases: []string{"dash", "d"},
	Short:   "Show project dashboard",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		p, err := db.GetProject(projectID)
		if err != nil {
			return err
		}

		counts, err := db.CountTasksByStatus(projectID)
		if err != nil {
			return err
		}

		// Header
		color.Cyan("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		color.Cyan("  PMAI Dashboard")
		color.Cyan("  Project: %s", p.Name)
		color.Cyan("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		fmt.Println()

		// Task summary
		total := 0
		for _, c := range counts {
			total += c
		}

		fmt.Println("Task Summary")
		statuses := []string{"backlog", "todo", "in_progress", "review", "done"}
		for _, s := range statuses {
			c := counts[s]
			fmt.Printf("  %-14s %d\n", s+":", c)
		}
		fmt.Printf("  %-14s %d\n", "─────────────", 0)
		fmt.Printf("  %-14s %d\n", "Total:", total)
		fmt.Println()

		// Progress bar
		done := counts["done"]
		if total > 0 {
			pct := (done * 100) / total
			filled := (done * 20) / total
			bar := ""
			for range filled {
				bar += "█"
			}
			for range 20 - filled {
				bar += "░"
			}
			fmt.Printf("  Progress: %s %d%%\n\n", bar, pct)
		}

		// Active sprint
		sprint, err := db.GetActiveSprint(projectID)
		if err != nil {
			return err
		}
		if sprint != nil {
			fmt.Printf("Active Sprint: %s\n", sprint.Name)
			if sprint.Goal != "" {
				fmt.Printf("  Goal: %s\n", sprint.Goal)
			}
			if sprint.EndDate != "" {
				fmt.Printf("  Ends: %s\n", sprint.EndDate)
			}

			sprintTasks, err := db.TasksForSprint(sprint.ID)
			if err == nil && len(sprintTasks) > 0 {
				sprintDone := 0
				for _, t := range sprintTasks {
					if t.Status == "done" {
						sprintDone++
					}
				}
				sprintTotal := len(sprintTasks)
				pct := (sprintDone * 100) / sprintTotal
				filled := (sprintDone * 20) / sprintTotal
				bar := ""
				for range filled {
					bar += "█"
				}
				for range 20 - filled {
					bar += "░"
				}
				fmt.Printf("  Sprint Progress: %s %d%% (%d/%d)\n", bar, pct, sprintDone, sprintTotal)
			}
			fmt.Println()
		}

		// Recent activity
		since := time.Now().Add(-24 * time.Hour)
		recent, err := db.RecentTasks(projectID, since)
		if err != nil {
			return err
		}
		if len(recent) > 0 {
			fmt.Println("Recent Activity (24h)")
			for _, t := range recent {
				fmt.Printf("  #%d [%s] %s\n", t.ID, colorStatus(t.Status), t.Title)
			}
		}

		return nil
	},
}
