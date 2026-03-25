package cmd

import (
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var sprintCmd = &cobra.Command{
	Use:     "sprint",
	Aliases: []string{"s"},
	Short:   "Manage sprints",
}

var sprintCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a new sprint",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		goal, _ := cmd.Flags().GetString("goal")
		start, _ := cmd.Flags().GetString("start")
		end, _ := cmd.Flags().GetString("end")

		sp, err := db.CreateSprint(projectID, args[0], goal, start, end)
		if err != nil {
			return fmt.Errorf("failed to create sprint: %w", err)
		}

		color.Green("Created sprint #%d: %s", sp.ID, sp.Name)
		return nil
	},
}

var sprintListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List sprints",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		sprints, err := db.ListSprints(projectID)
		if err != nil {
			return err
		}

		if len(sprints) == 0 {
			fmt.Println("No sprints found.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tSTATUS\tSTART\tEND\tGOAL")
		for _, sp := range sprints {
			statusStr := sp.Status
			if sp.Status == "active" {
				statusStr = color.GreenString("active")
			}
			fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%s\t%s\n",
				sp.ID, sp.Name, statusStr, sp.StartDate, sp.EndDate, truncate(sp.Goal, 30))
		}
		w.Flush()
		return nil
	},
}

var sprintStartCmd = &cobra.Command{
	Use:   "start <id>",
	Short: "Start a sprint",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid sprint ID: %s", args[0])
		}

		if err := db.UpdateSprintStatus(id, "active"); err != nil {
			return err
		}

		color.Green("Sprint #%d is now active", id)
		return nil
	},
}

var sprintCompleteCmd = &cobra.Command{
	Use:   "complete <id>",
	Short: "Complete a sprint",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid sprint ID: %s", args[0])
		}

		if err := db.UpdateSprintStatus(id, "completed"); err != nil {
			return err
		}

		color.Green("Sprint #%d completed", id)
		return nil
	},
}

var sprintAssignCmd = &cobra.Command{
	Use:   "assign <task-id> <sprint-id>",
	Short: "Assign a task to a sprint",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		taskID, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task ID: %s", args[0])
		}
		sprintID, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid sprint ID: %s", args[1])
		}

		if err := db.AssignTaskToSprint(taskID, sprintID); err != nil {
			return err
		}

		color.Green("Assigned task #%d to sprint #%d", taskID, sprintID)
		return nil
	},
}

var sprintBoardCmd = &cobra.Command{
	Use:   "board [sprint-id]",
	Short: "Show sprint board (kanban view)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		var sprintID int64
		var sprintName string

		if len(args) > 0 {
			sprintID, err = strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return fmt.Errorf("invalid sprint ID: %s", args[0])
			}
			sp, err := db.GetSprint(sprintID)
			if err != nil {
				return fmt.Errorf("sprint #%d not found", sprintID)
			}
			sprintName = sp.Name
		} else {
			sp, err := db.GetActiveSprint(projectID)
			if err != nil {
				return err
			}
			if sp == nil {
				return fmt.Errorf("no active sprint. Specify a sprint ID or start one first")
			}
			sprintID = sp.ID
			sprintName = sp.Name
		}

		tasks, err := db.TasksForSprint(sprintID)
		if err != nil {
			return err
		}

		color.Cyan("Sprint Board: %s (#%d)", sprintName, sprintID)
		fmt.Println()

		columns := []string{"backlog", "todo", "in_progress", "review", "done"}
		grouped := make(map[string][]string)
		for _, t := range tasks {
			label := fmt.Sprintf("#%d %s", t.ID, truncate(t.Title, 20))
			grouped[t.Status] = append(grouped[t.Status], label)
		}

		// Print column headers
		for _, col := range columns {
			fmt.Printf("%-25s", fmt.Sprintf("%s (%d)", col, len(grouped[col])))
		}
		fmt.Println()
		for range columns {
			fmt.Printf("%-25s", "───────────────────────")
		}
		fmt.Println()

		// Print rows
		maxRows := 0
		for _, col := range columns {
			if len(grouped[col]) > maxRows {
				maxRows = len(grouped[col])
			}
		}
		for i := range maxRows {
			for _, col := range columns {
				if i < len(grouped[col]) {
					fmt.Printf("%-25s", grouped[col][i])
				} else {
					fmt.Printf("%-25s", "")
				}
			}
			fmt.Println()
		}

		// Progress bar
		done := len(grouped["done"])
		total := len(tasks)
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
			fmt.Printf("\nProgress: %s %d%% (%d/%d done)\n", bar, pct, done, total)
		}

		return nil
	},
}

func init() {
	sprintCreateCmd.Flags().StringP("goal", "g", "", "Sprint goal")
	sprintCreateCmd.Flags().String("start", "", "Start date (YYYY-MM-DD)")
	sprintCreateCmd.Flags().String("end", "", "End date (YYYY-MM-DD)")

	sprintCmd.AddCommand(sprintCreateCmd)
	sprintCmd.AddCommand(sprintListCmd)
	sprintCmd.AddCommand(sprintStartCmd)
	sprintCmd.AddCommand(sprintCompleteCmd)
	sprintCmd.AddCommand(sprintAssignCmd)
	sprintCmd.AddCommand(sprintBoardCmd)
}
