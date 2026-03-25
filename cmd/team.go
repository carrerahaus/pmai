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
		skill, _ := cmd.Flags().GetString("skill")
		pattern, _ := cmd.Flags().GetString("pattern")

		m, err := db.AddTeamMember(projectID, args[0], email, github, role, skill, pattern)
		if err != nil {
			return fmt.Errorf("failed to add member: %w", err)
		}

		color.Green("Added %s (%s, %s) - %s responder", m.Name, m.Role, m.SkillLevel, m.ResponsePattern)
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
			fmt.Println("No team members.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tROLE\tSKILL\tGITHUB\tPATTERN")
		for _, m := range members {
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t@%s\t%s\n", m.ID, m.Name, m.Role, m.SkillLevel, m.GithubHandle, m.ResponsePattern)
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

		color.Yellow("Removed %s", args[0])
		return nil
	},
}

var teamScheduleCmd = &cobra.Command{
	Use:   "schedule <name>",
	Short: "Set a member's work schedule",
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

		tz, _ := cmd.Flags().GetString("timezone")
		start, _ := cmd.Flags().GetString("start")
		end, _ := cmd.Flags().GetString("end")
		days, _ := cmd.Flags().GetString("days")
		hours, _ := cmd.Flags().GetInt("hours")

		if err := db.SetSchedule(m.ID, tz, start, end, days, hours); err != nil {
			return err
		}

		color.Green("Schedule set for %s: %s %s-%s (%s) %dh/week", m.Name, tz, start, end, days, hours)
		return nil
	},
}

var teamDayoffCmd = &cobra.Command{
	Use:   "dayoff <name>",
	Short: "Add a day off for a member",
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

		date, _ := cmd.Flags().GetString("date")
		reason, _ := cmd.Flags().GetString("reason")

		if err := db.AddDayOff(m.ID, date, reason); err != nil {
			return err
		}

		color.Green("Added day off for %s on %s (%s)", m.Name, date, reason)
		return nil
	},
}

var teamAvailabilityCmd = &cobra.Command{
	Use:     "availability",
	Aliases: []string{"avail"},
	Short:   "Show who is available right now",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		members, err := db.ListTeamMembers(projectID)
		if err != nil {
			return err
		}

		fmt.Println("Team Availability (now):")
		for _, m := range members {
			available := db.IsAvailable(m.ID, currentTime())
			sched, _ := db.GetSchedule(m.ID)

			status := color.GreenString("AVAILABLE")
			if !available {
				status = color.RedString("UNAVAILABLE")
			}

			tz := "no schedule set"
			if sched != nil {
				tz = fmt.Sprintf("%s %s-%s", sched.Timezone, sched.WorkStart, sched.WorkEnd)
			}

			fmt.Printf("  %s %-20s %s\n", status, m.Name, tz)
		}
		return nil
	},
}

var teamWorkloadCmd = &cobra.Command{
	Use:   "workload",
	Short: "Show team workload distribution",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}
		printWorkload(projectID)
		return nil
	},
}

var teamDiscordCmd = &cobra.Command{
	Use:   "discord <name> --id <discord-user-id>",
	Short: "Set a member's Discord user ID for DMs",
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

		discordID, _ := cmd.Flags().GetString("id")
		if discordID == "" {
			return fmt.Errorf("--id required")
		}

		if err := db.SetDiscordID(m.ID, discordID); err != nil {
			return err
		}

		color.Green("Discord ID set for %s: %s", m.Name, discordID)
		return nil
	},
}

func init() {
	teamAddCmd.Flags().StringP("email", "e", "", "Email")
	teamAddCmd.Flags().StringP("github", "g", "", "GitHub handle")
	teamAddCmd.Flags().StringP("role", "r", "", "Role")
	teamAddCmd.Flags().StringP("skill", "s", "mid", "Skill level: junior, mid, senior, lead")
	teamAddCmd.Flags().StringP("pattern", "p", "normal", "Response pattern: fast, normal, slow, unresponsive")

	teamScheduleCmd.Flags().String("timezone", "UTC", "Timezone (e.g., America/Mexico_City)")
	teamScheduleCmd.Flags().String("start", "09:00", "Work start time")
	teamScheduleCmd.Flags().String("end", "18:00", "Work end time")
	teamScheduleCmd.Flags().String("days", "mon,tue,wed,thu,fri", "Work days")
	teamScheduleCmd.Flags().Int("hours", 40, "Hours per week")

	teamDayoffCmd.Flags().String("date", "", "Date (YYYY-MM-DD)")
	teamDayoffCmd.Flags().String("reason", "", "Reason")

	teamDiscordCmd.Flags().String("id", "", "Discord user ID")

	teamCmd.AddCommand(teamAddCmd)
	teamCmd.AddCommand(teamListCmd)
	teamCmd.AddCommand(teamRemoveCmd)
	teamCmd.AddCommand(teamScheduleCmd)
	teamCmd.AddCommand(teamDayoffCmd)
	teamCmd.AddCommand(teamAvailabilityCmd)
	teamCmd.AddCommand(teamWorkloadCmd)
	teamCmd.AddCommand(teamDiscordCmd)
}
