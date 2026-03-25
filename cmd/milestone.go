package cmd

import (
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var milestoneCmd = &cobra.Command{
	Use:     "milestone",
	Aliases: []string{"ms"},
	Short:   "Manage project milestones",
}

var milestoneCreateCmd = &cobra.Command{
	Use:   "create <title>",
	Short: "Create a milestone",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		desc, _ := cmd.Flags().GetString("description")
		target, _ := cmd.Flags().GetString("target")

		m, err := db.CreateMilestone(projectID, args[0], desc, target)
		if err != nil {
			return err
		}

		color.Green("Created milestone #%d: %s (target: %s)", m.ID, m.Title, m.TargetDate)
		return nil
	},
}

var milestoneListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List milestones",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		milestones, err := db.ListMilestones(projectID)
		if err != nil {
			return err
		}

		if len(milestones) == 0 {
			fmt.Println("No milestones.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATUS\tTARGET\tDAYS LEFT\tTITLE")
		for _, m := range milestones {
			daysLeft := ""
			if m.TargetDate != "" && m.Status == "active" {
				if t, err := time.Parse("2006-01-02", m.TargetDate); err == nil {
					days := int(time.Until(t).Hours() / 24)
					if days < 0 {
						daysLeft = color.RedString("%d (OVERDUE)", days)
					} else if days < 7 {
						daysLeft = color.YellowString("%d", days)
					} else {
						daysLeft = fmt.Sprintf("%d", days)
					}
				}
			}
			statusStr := m.Status
			if m.Status == "completed" {
				statusStr = color.GreenString("completed")
			}
			fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%s\n",
				m.ID, statusStr, m.TargetDate, daysLeft, m.Title)
		}
		w.Flush()
		return nil
	},
}

var milestoneCompleteCmd = &cobra.Command{
	Use:   "complete <id>",
	Short: "Mark milestone as completed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		if err := db.CompleteMilestone(id); err != nil {
			return err
		}
		color.Green("Milestone #%d completed!", id)
		return nil
	},
}

func init() {
	milestoneCreateCmd.Flags().StringP("description", "d", "", "Description")
	milestoneCreateCmd.Flags().StringP("target", "t", "", "Target date (YYYY-MM-DD)")

	milestoneCmd.AddCommand(milestoneCreateCmd)
	milestoneCmd.AddCommand(milestoneListCmd)
	milestoneCmd.AddCommand(milestoneCompleteCmd)

	rootCmd.AddCommand(milestoneCmd)
}
