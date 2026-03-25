package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var projectCmd = &cobra.Command{
	Use:     "project",
	Aliases: []string{"p"},
	Short:   "Manage projects",
}

var projectCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a new project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		desc, _ := cmd.Flags().GetString("description")
		p, err := db.CreateProject(args[0], desc)
		if err != nil {
			return fmt.Errorf("failed to create project: %w", err)
		}

		// Auto-switch to the new project
		if err := cfg.SetActiveProject(p.Name); err != nil {
			return err
		}

		color.Green("Created project %q (id: %d)", p.Name, p.ID)
		color.Cyan("Switched to project %q", p.Name)
		return nil
	},
}

var projectListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List all projects",
	RunE: func(cmd *cobra.Command, args []string) error {
		all, _ := cmd.Flags().GetBool("all")
		status := "active"
		if all {
			status = ""
		}

		projects, err := db.ListProjects(status)
		if err != nil {
			return err
		}

		if len(projects) == 0 {
			fmt.Println("No projects found. Create one with: pmai project create <name>")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tSTATUS\tDESCRIPTION\tCREATED")
		for _, p := range projects {
			marker := "  "
			if p.Name == cfg.ActiveProject {
				marker = color.CyanString("* ")
			}
			fmt.Fprintf(w, "%s%d\t%s\t%s\t%s\t%s\n",
				marker, p.ID, p.Name, p.Status, truncate(p.Description, 40), p.CreatedAt.Format("2006-01-02"))
		}
		w.Flush()
		return nil
	},
}

var projectSwitchCmd = &cobra.Command{
	Use:   "switch <name>",
	Short: "Switch active project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := db.GetProjectByName(args[0])
		if err != nil {
			return fmt.Errorf("project %q not found", args[0])
		}
		if err := cfg.SetActiveProject(args[0]); err != nil {
			return err
		}
		color.Cyan("Switched to project %q", args[0])
		return nil
	},
}

var projectDeleteCmd = &cobra.Command{
	Use:   "delete <name>",
	Short: "Delete a project and all its data",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := db.GetProjectByName(args[0])
		if err != nil {
			return fmt.Errorf("project %q not found", args[0])
		}
		if err := db.DeleteProject(p.ID); err != nil {
			return err
		}
		if cfg.ActiveProject == args[0] {
			cfg.SetActiveProject("")
		}
		color.Yellow("Deleted project %q", args[0])
		return nil
	},
}

var projectArchiveCmd = &cobra.Command{
	Use:   "archive <name>",
	Short: "Archive a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := db.GetProjectByName(args[0])
		if err != nil {
			return fmt.Errorf("project %q not found", args[0])
		}
		if err := db.ArchiveProject(p.ID); err != nil {
			return err
		}
		color.Yellow("Archived project %q", args[0])
		return nil
	},
}

var projectInfoCmd = &cobra.Command{
	Use:   "info",
	Short: "Show active project details",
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

		color.Cyan("Project: %s", p.Name)
		fmt.Printf("Description: %s\n", p.Description)
		fmt.Printf("Status: %s\n", p.Status)
		if p.Repo != "" {
			fmt.Printf("Repo: %s\n", p.Repo)
		}
		fmt.Printf("Created: %s\n", p.CreatedAt.Format("2006-01-02 15:04"))
		fmt.Println()

		total := 0
		for _, c := range counts {
			total += c
		}
		fmt.Printf("Tasks: %d total\n", total)
		for _, s := range []string{"backlog", "todo", "in_progress", "review", "done"} {
			if c, ok := counts[s]; ok {
				fmt.Printf("  %-12s %d\n", s+":", c)
			}
		}
		return nil
	},
}

func init() {
	projectCreateCmd.Flags().StringP("description", "d", "", "Project description")

	projectListCmd.Flags().BoolP("all", "a", false, "Include archived projects")

	projectCmd.AddCommand(projectCreateCmd)
	projectCmd.AddCommand(projectListCmd)
	projectCmd.AddCommand(projectSwitchCmd)
	projectCmd.AddCommand(projectDeleteCmd)
	projectCmd.AddCommand(projectArchiveCmd)
	projectCmd.AddCommand(projectInfoCmd)
	projectCmd.AddCommand(projectLinkCmd)
}

var projectLinkCmd = &cobra.Command{
	Use:   "link <owner/repo>",
	Short: "Link a GitHub repo to the active project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}
		if err := db.LinkRepo(projectID, args[0]); err != nil {
			return err
		}
		color.Green("Linked repo %s to active project", args[0])
		return nil
	},
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
