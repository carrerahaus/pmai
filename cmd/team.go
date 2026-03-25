package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var teamCmd = &cobra.Command{
	Use:   "team",
	Short: "Manage team members",
}

var teamAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a team member",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		email, _ := cmd.Flags().GetString("email")
		github, _ := cmd.Flags().GetString("github")
		role, _ := cmd.Flags().GetString("role")
		pattern, _ := cmd.Flags().GetString("pattern")

		m, err := db.AddTeamMember(projectID, args[0], email, github, role, pattern)
		if err != nil {
			return fmt.Errorf("failed to add member: %w", err)
		}

		color.Green("Added %s (%s) - %s responder", m.Name, m.Role, m.ResponsePattern)
		return nil
	},
}

var teamListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List team members",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		members, err := db.ListTeamMembers(projectID)
		if err != nil {
			return err
		}

		if len(members) == 0 {
			fmt.Println("No team members. Add one with: pmai team add <name>")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tROLE\tGITHUB\tPATTERN")
		for _, m := range members {
			fmt.Fprintf(w, "%d\t%s\t%s\t@%s\t%s\n", m.ID, m.Name, m.Role, m.GithubHandle, m.ResponsePattern)
		}
		w.Flush()
		return nil
	},
}

var teamRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove a team member",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		m, err := db.GetTeamMemberByName(projectID, args[0])
		if err != nil {
			return fmt.Errorf("member %q not found", args[0])
		}

		if err := db.RemoveTeamMember(m.ID); err != nil {
			return err
		}

		color.Yellow("Removed %s from the team", args[0])
		return nil
	},
}

func init() {
	teamAddCmd.Flags().StringP("email", "e", "", "Email address")
	teamAddCmd.Flags().StringP("github", "g", "", "GitHub handle")
	teamAddCmd.Flags().StringP("role", "r", "", "Role (e.g., Frontend Lead)")
	teamAddCmd.Flags().StringP("pattern", "p", "normal", "Response pattern: fast, normal, slow, unresponsive")

	teamCmd.AddCommand(teamAddCmd)
	teamCmd.AddCommand(teamListCmd)
	teamCmd.AddCommand(teamRemoveCmd)
}
