package cmd

import (
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var checkinCmd = &cobra.Command{
	Use:     "checkin",
	Aliases: []string{"ci"},
	Short:   "Manage AI-scheduled check-in meetings",
}

var checkinListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List check-ins",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		status, _ := cmd.Flags().GetString("status")
		checkins, err := db.ListCheckIns(projectID, status)
		if err != nil {
			return err
		}

		if len(checkins) == 0 {
			fmt.Println("No check-ins found.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATUS\tSCHEDULED\tDURATION\tATTENDEES\tTITLE")
		for _, c := range checkins {
			fmt.Fprintf(w, "#%d\t%s\t%s\t%dm\t%s\t%s\n",
				c.ID, c.Status, c.ScheduledAt.Format("Jan 2 15:04"), c.Duration,
				truncate(c.Attendees, 30), truncate(c.Title, 30))
		}
		w.Flush()
		return nil
	},
}

var checkinShowCmd = &cobra.Command{
	Use:   "show <id>",
	Short: "Show check-in details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		c, err := db.GetCheckIn(id)
		if err != nil {
			return fmt.Errorf("check-in #%d not found", id)
		}

		color.Cyan("Check-in #%d: %s", c.ID, c.Title)
		fmt.Printf("Status:    %s\n", c.Status)
		fmt.Printf("Scheduled: %s\n", c.ScheduledAt.Format("2006-01-02 15:04"))
		fmt.Printf("Duration:  %d min\n", c.Duration)
		fmt.Printf("Attendees: %s\n", c.Attendees)
		if c.Reason != "" {
			fmt.Printf("Reason:    %s\n", c.Reason)
		}
		if c.Agenda != "" {
			fmt.Printf("\nAgenda:\n%s\n", c.Agenda)
		}
		if c.Notes != "" {
			fmt.Printf("\nNotes:\n%s\n", c.Notes)
		}
		return nil
	},
}

var checkinCompleteCmd = &cobra.Command{
	Use:   "complete <id>",
	Short: "Mark check-in as completed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		notes, _ := cmd.Flags().GetString("notes")
		if err := db.CompleteCheckIn(id, notes); err != nil {
			return err
		}
		color.Green("Check-in #%d completed", id)
		return nil
	},
}

var checkinCancelCmd = &cobra.Command{
	Use:   "cancel <id>",
	Short: "Cancel a scheduled check-in",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		if err := db.CancelCheckIn(id); err != nil {
			return err
		}
		color.Yellow("Check-in #%d cancelled", id)
		return nil
	},
}

func init() {
	checkinListCmd.Flags().String("status", "", "Filter by status")
	checkinCompleteCmd.Flags().StringP("notes", "n", "", "Meeting notes")

	checkinCmd.AddCommand(checkinListCmd)
	checkinCmd.AddCommand(checkinShowCmd)
	checkinCmd.AddCommand(checkinCompleteCmd)
	checkinCmd.AddCommand(checkinCancelCmd)

	rootCmd.AddCommand(checkinCmd)
}
