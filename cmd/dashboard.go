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

		counts, _ := db.CountTasksByStatus(projectID)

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
		for _, s := range []string{"backlog", "todo", "in_progress", "review", "done"} {
			c := counts[s]
			fmt.Printf("  %-14s %d\n", s+":", c)
		}
		fmt.Printf("  %-14s\n", "─────────────")
		fmt.Printf("  %-14s %d\n", "Total:", total)
		fmt.Println()

		// Progress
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

		// Sprint
		sprint, _ := db.GetActiveSprint(projectID)
		if sprint != nil {
			fmt.Printf("Active Sprint: %s\n", sprint.Name)
			if sprint.Goal != "" {
				fmt.Printf("  Goal: %s\n", sprint.Goal)
			}
			if sprint.EndDate != "" {
				fmt.Printf("  Ends: %s\n", sprint.EndDate)
			}

			donePts, totalPts := db.SprintVelocity(sprint.ID)
			if totalPts > 0 {
				pct := (donePts * 100) / totalPts
				filled := (donePts * 20) / totalPts
				bar := ""
				for range filled {
					bar += "█"
				}
				for range 20 - filled {
					bar += "░"
				}
				fmt.Printf("  Velocity: %s %d%% (%d/%d pts)\n", bar, pct, donePts, totalPts)
			}

			tasks, _ := db.TasksForSprint(sprint.ID)
			sprintDone := 0
			for _, t := range tasks {
				if t.Status == "done" {
					sprintDone++
				}
			}
			if len(tasks) > 0 {
				fmt.Printf("  Tasks: %d/%d done\n", sprintDone, len(tasks))
			}
			fmt.Println()
		}

		// Workload
		workloads, _ := db.TeamWorkload(projectID)
		if len(workloads) > 0 {
			fmt.Println("Team Workload")
			for _, w := range workloads {
				load := "OK"
				if w.LoadScore > 1.5 {
					load = color.RedString("OVERLOADED")
				} else if w.LoadScore > 1.0 {
					load = color.YellowString("HIGH")
				} else if w.OpenTasks == 0 {
					load = color.HiBlackString("IDLE")
				}
				fmt.Printf("  %-20s %d tasks, %d pts (%s, %s) %s\n",
					w.Member.Name, w.OpenTasks, w.TotalPoints, w.Member.SkillLevel, w.Member.ResponsePattern, load)
			}
			fmt.Println()
		}

		// Milestones
		milestones, _ := db.ListMilestones(projectID)
		if len(milestones) > 0 {
			fmt.Println("Milestones")
			for _, m := range milestones {
				status := m.Status
				extra := ""
				if m.TargetDate != "" && m.Status == "active" {
					if t, err := time.Parse("2006-01-02", m.TargetDate); err == nil {
						days := int(time.Until(t).Hours() / 24)
						if days < 0 {
							extra = color.RedString(" (%d days OVERDUE)", -days)
						} else {
							extra = fmt.Sprintf(" (%d days left)", days)
						}
					}
				}
				if m.Status == "completed" {
					status = color.GreenString("done")
				}
				fmt.Printf("  [%s] %s — %s%s\n", status, m.Title, m.TargetDate, extra)
			}
			fmt.Println()
		}

		// Risks
		risks, _ := db.ListRisks(projectID, "open")
		if len(risks) > 0 {
			fmt.Printf("Open Risks: %d\n", len(risks))
			for _, r := range risks {
				fmt.Printf("  [%s/%s] %s\n", colorPriority(r.Impact), r.Likelihood, r.Title)
			}
			fmt.Println()
		}

		// Upcoming check-in
		ci, _ := db.UpcomingCheckIn(projectID)
		if ci != nil {
			fmt.Printf("Next Check-in: %s at %s (%dm)\n\n",
				ci.Title, ci.ScheduledAt.Format("Jan 2 15:04"), ci.Duration)
		}

		// Recent activity
		since := time.Now().Add(-24 * time.Hour)
		recent, _ := db.RecentTasks(projectID, since)
		if len(recent) > 0 {
			fmt.Println("Recent Activity (24h)")
			for _, t := range recent {
				fmt.Printf("  #%d [%s] %s\n", t.ID, colorStatus(t.Status), t.Title)
			}
		}

		return nil
	},
}
