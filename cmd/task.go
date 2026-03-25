package cmd

import (
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var taskCmd = &cobra.Command{
	Use:     "task",
	Aliases: []string{"t"},
	Short:   "Manage tasks",
}

var taskCreateCmd = &cobra.Command{
	Use:   "create <title>",
	Short: "Create a new task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		desc, _ := cmd.Flags().GetString("description")
		priority, _ := cmd.Flags().GetString("priority")
		labels, _ := cmd.Flags().GetString("labels")
		assignee, _ := cmd.Flags().GetString("assignee")
		sprintIDStr, _ := cmd.Flags().GetString("sprint")

		var sprintID *int64
		if sprintIDStr != "" {
			id, err := strconv.ParseInt(sprintIDStr, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid sprint ID: %s", sprintIDStr)
			}
			sprintID = &id
		}

		t, err := db.CreateTask(projectID, args[0], desc, priority, labels, assignee, sprintID)
		if err != nil {
			return fmt.Errorf("failed to create task: %w", err)
		}

		color.Green("Created task #%d: %s", t.ID, t.Title)
		return nil
	},
}

var taskListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List tasks",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		status, _ := cmd.Flags().GetString("status")
		priority, _ := cmd.Flags().GetString("priority")
		sprintStr, _ := cmd.Flags().GetString("sprint")

		var sprintID *int64
		if sprintStr != "" {
			id, err := strconv.ParseInt(sprintStr, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid sprint ID: %s", sprintStr)
			}
			sprintID = &id
		}

		tasks, err := db.ListTasks(projectID, status, priority, sprintID)
		if err != nil {
			return err
		}

		if len(tasks) == 0 {
			fmt.Println("No tasks found.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATUS\tPRIORITY\tTITLE\tASSIGNEE\tLABELS")
		for _, t := range tasks {
			statusStr := colorStatus(t.Status)
			priorityStr := colorPriority(t.Priority)
			fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%s\t%s\n",
				t.ID, statusStr, priorityStr, truncate(t.Title, 40), t.Assignee, t.Labels)
		}
		w.Flush()
		return nil
	},
}

var taskShowCmd = &cobra.Command{
	Use:   "show <id>",
	Short: "Show task details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task ID: %s", args[0])
		}

		t, err := db.GetTask(id)
		if err != nil {
			return fmt.Errorf("task #%d not found", id)
		}

		color.Cyan("Task #%d: %s", t.ID, t.Title)
		fmt.Printf("Status:      %s\n", colorStatus(t.Status))
		fmt.Printf("Priority:    %s\n", colorPriority(t.Priority))
		if t.Description != "" {
			fmt.Printf("Description: %s\n", t.Description)
		}
		if t.Assignee != "" {
			fmt.Printf("Assignee:    %s\n", t.Assignee)
		}
		if t.Labels != "" {
			fmt.Printf("Labels:      %s\n", t.Labels)
		}
		if t.SprintID != nil {
			fmt.Printf("Sprint:      #%d\n", *t.SprintID)
		}
		fmt.Printf("Created:     %s\n", t.CreatedAt.Format("2006-01-02 15:04"))
		fmt.Printf("Updated:     %s\n", t.UpdatedAt.Format("2006-01-02 15:04"))
		return nil
	},
}

var taskUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Update a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task ID: %s", args[0])
		}

		fields := make(map[string]any)
		if cmd.Flags().Changed("status") {
			v, _ := cmd.Flags().GetString("status")
			fields["status"] = v
		}
		if cmd.Flags().Changed("priority") {
			v, _ := cmd.Flags().GetString("priority")
			fields["priority"] = v
		}
		if cmd.Flags().Changed("title") {
			v, _ := cmd.Flags().GetString("title")
			fields["title"] = v
		}
		if cmd.Flags().Changed("description") {
			v, _ := cmd.Flags().GetString("description")
			fields["description"] = v
		}
		if cmd.Flags().Changed("assignee") {
			v, _ := cmd.Flags().GetString("assignee")
			fields["assignee"] = v
		}
		if cmd.Flags().Changed("labels") {
			v, _ := cmd.Flags().GetString("labels")
			fields["labels"] = v
		}
		if cmd.Flags().Changed("sprint") {
			v, _ := cmd.Flags().GetString("sprint")
			if v == "" {
				fields["sprint_id"] = nil
			} else {
				sid, err := strconv.ParseInt(v, 10, 64)
				if err != nil {
					return fmt.Errorf("invalid sprint ID: %s", v)
				}
				fields["sprint_id"] = sid
			}
		}

		if len(fields) == 0 {
			return fmt.Errorf("no fields to update. Use flags like --status, --priority, --title")
		}

		if err := db.UpdateTask(id, fields); err != nil {
			return err
		}

		color.Green("Updated task #%d", id)
		return nil
	},
}

var taskMoveCmd = &cobra.Command{
	Use:   "move <id> <status>",
	Short: "Move task to a status (backlog, todo, in_progress, review, done)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task ID: %s", args[0])
		}

		validStatuses := map[string]bool{
			"backlog": true, "todo": true, "in_progress": true, "review": true, "done": true,
		}
		if !validStatuses[args[1]] {
			return fmt.Errorf("invalid status %q. Valid: backlog, todo, in_progress, review, done", args[1])
		}

		if err := db.UpdateTaskStatus(id, args[1]); err != nil {
			return err
		}

		color.Green("Moved task #%d to %s", id, colorStatus(args[1]))
		return nil
	},
}

var taskDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task ID: %s", args[0])
		}

		if err := db.DeleteTask(id); err != nil {
			return err
		}

		color.Yellow("Deleted task #%d", id)
		return nil
	},
}

func init() {
	taskCreateCmd.Flags().StringP("description", "d", "", "Task description")
	taskCreateCmd.Flags().StringP("priority", "p", "medium", "Priority: low, medium, high, critical")
	taskCreateCmd.Flags().StringP("labels", "l", "", "Comma-separated labels")
	taskCreateCmd.Flags().StringP("assignee", "a", "", "Assignee")
	taskCreateCmd.Flags().StringP("sprint", "s", "", "Sprint ID")

	taskListCmd.Flags().String("status", "", "Filter by status")
	taskListCmd.Flags().String("priority", "", "Filter by priority")
	taskListCmd.Flags().String("sprint", "", "Filter by sprint ID")

	taskUpdateCmd.Flags().StringP("status", "s", "", "New status")
	taskUpdateCmd.Flags().StringP("priority", "p", "", "New priority")
	taskUpdateCmd.Flags().StringP("title", "t", "", "New title")
	taskUpdateCmd.Flags().StringP("description", "d", "", "New description")
	taskUpdateCmd.Flags().StringP("assignee", "a", "", "New assignee")
	taskUpdateCmd.Flags().StringP("labels", "l", "", "New labels")
	taskUpdateCmd.Flags().String("sprint", "", "Sprint ID (empty to unassign)")

	taskCmd.AddCommand(taskCreateCmd)
	taskCmd.AddCommand(taskListCmd)
	taskCmd.AddCommand(taskShowCmd)
	taskCmd.AddCommand(taskUpdateCmd)
	taskCmd.AddCommand(taskMoveCmd)
	taskCmd.AddCommand(taskDeleteCmd)
}

func colorStatus(s string) string {
	switch s {
	case "done":
		return color.GreenString(s)
	case "in_progress":
		return color.YellowString(s)
	case "review":
		return color.MagentaString(s)
	case "todo":
		return color.CyanString(s)
	default:
		return s
	}
}

func colorPriority(p string) string {
	switch p {
	case "critical":
		return color.RedString(p)
	case "high":
		return color.YellowString(p)
	case "medium":
		return p
	case "low":
		return color.HiBlackString(p)
	default:
		return p
	}
}
