package cmd

import (
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var riskCmd = &cobra.Command{
	Use:   "risk",
	Short: "Manage risk register",
}

var riskAddCmd = &cobra.Command{
	Use:   "add <title>",
	Short: "Add a risk to the register",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		impact, _ := cmd.Flags().GetString("impact")
		likelihood, _ := cmd.Flags().GetString("likelihood")
		mitigation, _ := cmd.Flags().GetString("mitigation")
		owner, _ := cmd.Flags().GetString("owner")

		r, err := db.AddRisk(projectID, args[0], impact, likelihood, mitigation, owner)
		if err != nil {
			return err
		}

		color.Green("Added risk #%d: %s [%s/%s]", r.ID, r.Title, r.Impact, r.Likelihood)
		return nil
	},
}

var riskListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List risks",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		all, _ := cmd.Flags().GetBool("all")
		status := "open"
		if all {
			status = ""
		}

		risks, err := db.ListRisks(projectID, status)
		if err != nil {
			return err
		}

		if len(risks) == 0 {
			fmt.Println("No risks.")
			return nil
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATUS\tIMPACT\tLIKELIHOOD\tOWNER\tTITLE")
		for _, r := range risks {
			impactStr := r.Impact
			if r.Impact == "critical" || r.Impact == "high" {
				impactStr = color.RedString(r.Impact)
			}
			fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%s\t%s\n",
				r.ID, r.Status, impactStr, r.Likelihood, r.Owner, truncate(r.Title, 40))
		}
		w.Flush()
		return nil
	},
}

var riskResolveCmd = &cobra.Command{
	Use:   "resolve <id>",
	Short: "Resolve a risk",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := strconv.ParseInt(args[0], 10, 64)
		if err := db.ResolveRisk(id); err != nil {
			return err
		}
		color.Green("Risk #%d resolved", id)
		return nil
	},
}

func init() {
	riskAddCmd.Flags().String("impact", "medium", "Impact: low, medium, high, critical")
	riskAddCmd.Flags().String("likelihood", "medium", "Likelihood: low, medium, high")
	riskAddCmd.Flags().StringP("mitigation", "m", "", "Mitigation plan")
	riskAddCmd.Flags().StringP("owner", "o", "", "Risk owner")

	riskListCmd.Flags().BoolP("all", "a", false, "Include resolved risks")

	riskCmd.AddCommand(riskAddCmd)
	riskCmd.AddCommand(riskListCmd)
	riskCmd.AddCommand(riskResolveCmd)

	rootCmd.AddCommand(riskCmd)
}
