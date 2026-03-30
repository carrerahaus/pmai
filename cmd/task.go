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
		complexity, _ := cmd.Flags().GetString("complexity")
		estimate, _ := cmd.Flags().GetInt("estimate")
		labels, _ := cmd.Flags().GetString("labels")
		assignee, _ := cmd.Flags().GetString("assignee")
		sprintStr, _ := cmd.Flags().GetString("sprint")

		var sprintID *int64
		if sprintStr != "" {
			id, err := strconv.ParseInt(sprintStr, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid sprint ID")
			}
			sprintID = &id
		}

		due, _ := cmd.Flags().GetString("due")
		criteria, _ := cmd.Flags().GetString("criteria")

		t, err := db.CreateTask(projectID, args[0], desc, priority, complexity, estimate, labels, assignee, sprintID, due)
		if err != nil {
			return fmt.Errorf("failed to create task: %w", err)
		}

		if criteria != "" {
			db.SetCompletionCriteria(t.ID, criteria)
		}
		color.Green("Created task #%d: %s [%s, %s, %dpts]", t.ID, t.Title, t.Priority, t.Complexity, t.Estimate)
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
			id, _ := strconv.ParseInt(sprintStr, 10, 64)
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
		fmt.Fprintln(w, "ID\tSTATUS\tPRI\tCOMPLEX\tPTS\tTITLE\tASSIGNEE")
		for _, t := range tasks {
			blocked := ""
			if db.IsBlocked(t.ID) {
				blocked = color.RedString(" BLOCKED")
			}
			fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%d\t%s%s\t%s\n",
				t.ID, colorStatus(t.Status), colorPriority(t.Priority),
				t.Complexity, t.Estimate, truncate(t.Title, 35), blocked, t.Assignee)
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
		id, _ := strconv.ParseInt(args[0], 10, 64)
		t, err := db.GetTask(id)
		if err != nil {
			return fmt.Errorf("task #%d not found", id)
		}

		color.Cyan("Task #%d: %s", t.ID, t.Title)
		fmt.Printf("Status:      %s\n", colorStatus(t.Status))
		fmt.Printf("Priority:    %s\n", colorPriority(t.Priority))
		fmt.Printf("Complexity:  %s\n", t.Complexity)
		fmt.Printf("Estimate:    %d pts\n", t.Estimate)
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

		// Blockers
		blockers, _ := db.GetBlockers(t.ID)
		if len(blockers) > 0 {
			color.Red("Blocked by:")
			for _, b := range blockers {
				fmt.Printf("  #%d %s [%s]\n", b.ID, b.Title, b.Status)
			}
		}

		// Time tracked
		totalMin := db.TotalTimeForTask(t.ID)
		if totalMin > 0 {
			fmt.Printf("Time spent:  %dh %dm\n", totalMin/60, totalMin%60)
		}

		if t.DueDate != "" {
			fmt.Printf("Due:         %s\n", t.DueDate)
		}
		if t.CompletionCriteria != "" {
			fmt.Printf("Criteria:    %s\n", t.CompletionCriteria)
		}

		// Follow-up history
		msgs, _ := db.MessagesForTask(t.ID)
		if len(msgs) > 0 {
			fmt.Printf("Follow-ups:  %d/3\n", msgs[0].Attempt)
			// Show in chronological order (msgs are DESC)
			for i := len(msgs) - 1; i >= 0; i-- {
				m := msgs[i]
				preview := m.Content
				if len(preview) > 60 {
					preview = preview[:60] + "..."
				}
				fmt.Printf("  %d/3  %s  %-10s  %s  \"%s\"\n", m.Attempt, m.SentAt.Format("Jan 2 15:04"), m.MsgType, m.MemberName, preview)
			}
		} else {
			fmt.Printf("Follow-ups:  0/3\n")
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
		id, _ := strconv.ParseInt(args[0], 10, 64)
		fields := make(map[string]any)

		for _, f := range []struct{ flag, col string }{
			{"status", "status"}, {"priority", "priority"}, {"title", "title"},
			{"description", "description"}, {"assignee", "assignee"}, {"labels", "labels"},
			{"complexity", "complexity"}, {"criteria", "completion_criteria"}, {"due", "due_date"},
		} {
			if cmd.Flags().Changed(f.flag) {
				v, _ := cmd.Flags().GetString(f.flag)
				fields[f.col] = v
			}
		}
		if cmd.Flags().Changed("estimate") {
			v, _ := cmd.Flags().GetInt("estimate")
			fields["estimate"] = v
		}
		if cmd.Flags().Changed("sprint") {
			v, _ := cmd.Flags().GetString("sprint")
			if v == "" {
				fields["sprint_id"] = nil
			} else {
				sid, _ := strconv.ParseInt(v, 10, 64)
				fields["sprint_id"] = sid
			}
		}

		if len(fields) == 0 {
			return fmt.Errorf("no fields to update")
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
	Short: "Move task to a status",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		valid := map[string]bool{"backlog": true, "todo": true, "in_progress": true, "review": true, "done": true}
		if !valid[args[1]] {
			return fmt.Errorf("invalid status %q", args[1])
		}
		if err := db.UpdateTaskStatus(id, args[1]); err != nil {
			return err
		}
		color.Green("Moved task #%d to %s", id, args[1])
		return nil
	},
}

var taskDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		if err := db.DeleteTask(id); err != nil {
			return err
		}
		color.Yellow("Deleted task #%d", id)
		return nil
	},
}

var taskBlockCmd = &cobra.Command{
	Use:   "block <id> --by <blocker-id>",
	Short: "Mark a task as blocked by another task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		byStr, _ := cmd.Flags().GetString("by")
		byID, err := strconv.ParseInt(byStr, 10, 64)
		if err != nil {
			return fmt.Errorf("--by requires a valid task ID")
		}
		if err := db.AddDependency(id, byID, "blocks"); err != nil {
			return err
		}
		color.Yellow("Task #%d is now blocked by #%d", id, byID)
		return nil
	},
}

var taskUnblockCmd = &cobra.Command{
	Use:   "unblock <id> --by <blocker-id>",
	Short: "Remove a blocker from a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		byStr, _ := cmd.Flags().GetString("by")
		byID, _ := strconv.ParseInt(byStr, 10, 64)
		if err := db.RemoveDependency(id, byID); err != nil {
			return err
		}
		color.Green("Removed blocker #%d from task #%d", byID, id)
		return nil
	},
}

var taskTimerStartCmd = &cobra.Command{
	Use:   "timer-start <task-id>",
	Short: "Start a time tracker for a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		// Use member ID 0 for self-tracking
		te, err := db.StartTimer(id, 0)
		if err != nil {
			return err
		}
		color.Green("Timer started for task #%d at %s", id, te.StartedAt.Format("15:04"))
		return nil
	},
}

var taskTimerStopCmd = &cobra.Command{
	Use:   "timer-stop <task-id>",
	Short: "Stop the time tracker for a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		te, err := db.StopTimer(id, 0)
		if err != nil {
			return err
		}
		color.Green("Timer stopped for task #%d: %dh %dm", id, te.Duration/60, te.Duration%60)
		return nil
	},
}

func init() {
	taskCreateCmd.Flags().StringP("description", "d", "", "Description")
	taskCreateCmd.Flags().StringP("priority", "p", "medium", "Priority: low, medium, high, critical")
	taskCreateCmd.Flags().StringP("complexity", "c", "moderate", "Complexity: simple, moderate, complex, expert")
	taskCreateCmd.Flags().IntP("estimate", "e", 0, "Story points estimate")
	taskCreateCmd.Flags().StringP("labels", "l", "", "Labels")
	taskCreateCmd.Flags().StringP("assignee", "a", "", "Assignee")
	taskCreateCmd.Flags().StringP("sprint", "s", "", "Sprint ID")
	taskCreateCmd.Flags().String("due", "", "Due date (YYYY-MM-DD)")
	taskCreateCmd.Flags().String("criteria", "", "Completion criteria (e.g. \"enviar captura del quiz\")")

	taskListCmd.Flags().String("status", "", "Filter by status")
	taskListCmd.Flags().String("priority", "", "Filter by priority")
	taskListCmd.Flags().String("sprint", "", "Filter by sprint")

	taskUpdateCmd.Flags().StringP("status", "s", "", "Status")
	taskUpdateCmd.Flags().StringP("priority", "p", "", "Priority")
	taskUpdateCmd.Flags().StringP("title", "t", "", "Title")
	taskUpdateCmd.Flags().StringP("description", "d", "", "Description")
	taskUpdateCmd.Flags().StringP("assignee", "a", "", "Assignee")
	taskUpdateCmd.Flags().StringP("labels", "l", "", "Labels")
	taskUpdateCmd.Flags().StringP("complexity", "c", "", "Complexity")
	taskUpdateCmd.Flags().IntP("estimate", "e", 0, "Story points")
	taskUpdateCmd.Flags().String("sprint", "", "Sprint ID")
	taskUpdateCmd.Flags().String("criteria", "", "Completion criteria")
	taskUpdateCmd.Flags().String("due", "", "Due date (YYYY-MM-DD)")

	taskBlockCmd.Flags().String("by", "", "Blocker task ID")
	taskUnblockCmd.Flags().String("by", "", "Blocker task ID")

	taskCmd.AddCommand(taskCreateCmd)
	taskCmd.AddCommand(taskListCmd)
	taskCmd.AddCommand(taskShowCmd)
	taskCmd.AddCommand(taskUpdateCmd)
	taskCmd.AddCommand(taskMoveCmd)
	taskCmd.AddCommand(taskDeleteCmd)
	taskCmd.AddCommand(taskBlockCmd)
	taskCmd.AddCommand(taskUnblockCmd)
	taskCmd.AddCommand(taskTimerStartCmd)
	taskCmd.AddCommand(taskTimerStopCmd)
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
	case "low":
		return color.HiBlackString(p)
	default:
		return p
	}
}

func currentTime() time.Time {
	return time.Now()
}
