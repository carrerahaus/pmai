package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var decisionCmd = &cobra.Command{
	Use:     "decision",
	Aliases: []string{"dec"},
	Short:   "Manage decision log",
}

var decisionAddCmd = &cobra.Command{
	Use:   "add <title>",
	Short: "Record a decision",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		ctx, _ := cmd.Flags().GetString("context")
		decision, _ := cmd.Flags().GetString("decision")
		by, _ := cmd.Flags().GetString("by")

		d, err := db.AddDecision(projectID, args[0], ctx, decision, by)
		if err != nil {
			return err
		}

		color.Green("Recorded decision #%d: %s", d.ID, d.Title)
		return nil
	},
}

var decisionListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List decisions",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		decisions, err := db.ListDecisions(projectID)
		if err != nil {
			return err
		}

		if len(decisions) == 0 {
			fmt.Println("No decisions recorded.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tDATE\tBY\tTITLE\tDECISION")
		for _, d := range decisions {
			fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%s\n",
				d.ID, d.DecidedAt.Format("Jan 2"), d.DecidedBy, truncate(d.Title, 30), truncate(d.Decision, 40))
		}
		w.Flush()
		return nil
	},
}

func init() {
	decisionAddCmd.Flags().StringP("context", "c", "", "Context for the decision")
	decisionAddCmd.Flags().StringP("decision", "d", "", "The decision made")
	decisionAddCmd.Flags().StringP("by", "b", "", "Who made the decision")

	decisionCmd.AddCommand(decisionAddCmd)
	decisionCmd.AddCommand(decisionListCmd)

	rootCmd.AddCommand(decisionCmd)
}
