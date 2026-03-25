package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/carrerahaus/pmai/internal/ai"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var aiCmd = &cobra.Command{
	Use:   "ai",
	Short: "AI-powered product management commands (Gemini)",
}

func getAIClient() (*ai.Client, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY not set")
	}
	return ai.NewClient(context.Background(), apiKey)
}

func getProjectContext() (string, error) {
	projectID, err := requireActiveProject()
	if err != nil {
		return "", err
	}
	return db.ProjectSummary(projectID)
}

var aiPRDCmd = &cobra.Command{
	Use:   "prd <brief>",
	Short: "Generate a PRD from a brief",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()
		ctx, _ := getProjectContext()
		color.Cyan("Generating PRD...")
		result, err := client.PRD(context.Background(), args[0], ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiBreakdownCmd = &cobra.Command{
	Use:   "breakdown <feature>",
	Short: "Break a feature into tasks",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()
		ctx, _ := getProjectContext()
		color.Cyan("Breaking down feature...")
		result, err := client.Breakdown(context.Background(), args[0], ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiPrioritizeCmd = &cobra.Command{
	Use:   "prioritize",
	Short: "AI backlog prioritization",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()
		ctx, err := getProjectContext()
		if err != nil {
			return err
		}
		color.Cyan("Analyzing backlog...")
		result, err := client.Prioritize(context.Background(), ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiReportCmd = &cobra.Command{
	Use:   "report",
	Short: "Generate status report",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()
		ctx, err := getProjectContext()
		if err != nil {
			return err
		}
		color.Cyan("Generating report...")
		result, err := client.Report(context.Background(), ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiRiskCmd = &cobra.Command{
	Use:   "risk-assess",
	Short: "AI risk assessment",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()
		ctx, err := getProjectContext()
		if err != nil {
			return err
		}
		color.Cyan("Assessing risks...")
		result, err := client.Risk(context.Background(), ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiStandupCmd = &cobra.Command{
	Use:   "standup",
	Short: "Generate standup summary",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()
		ctx, err := getProjectContext()
		if err != nil {
			return err
		}
		color.Cyan("Generating standup...")
		result, err := client.Standup(context.Background(), ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiAssignCmd = &cobra.Command{
	Use:   "assign <task-id>",
	Short: "AI-recommended task assignment based on skill/workload/availability",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		id, _ := strconv.ParseInt(args[0], 10, 64)
		task, err := db.GetTask(id)
		if err != nil {
			return fmt.Errorf("task #%d not found", id)
		}

		ctx, _ := getProjectContext()
		color.Cyan("Analyzing team for best assignee...")
		result, err := client.SmartAssign(context.Background(), task.Title, task.Complexity, ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiEstimateCmd = &cobra.Command{
	Use:   "estimate <task-id>",
	Short: "AI story point estimation",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		id, _ := strconv.ParseInt(args[0], 10, 64)
		task, err := db.GetTask(id)
		if err != nil {
			return fmt.Errorf("task #%d not found", id)
		}

		ctx, _ := getProjectContext()
		color.Cyan("Estimating task...")
		result, err := client.EstimateTask(context.Background(), task.Title, task.Description, task.Complexity, ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiSprintPlanCmd = &cobra.Command{
	Use:   "plan-sprint",
	Short: "AI sprint planning",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		ctx, err := getProjectContext()
		if err != nil {
			return err
		}

		color.Cyan("Planning sprint...")
		result, err := client.SprintPlan(context.Background(), ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

func init() {
	aiCmd.AddCommand(aiPRDCmd)
	aiCmd.AddCommand(aiBreakdownCmd)
	aiCmd.AddCommand(aiPrioritizeCmd)
	aiCmd.AddCommand(aiReportCmd)
	aiCmd.AddCommand(aiRiskCmd)
	aiCmd.AddCommand(aiStandupCmd)
	aiCmd.AddCommand(aiAssignCmd)
	aiCmd.AddCommand(aiEstimateCmd)
	aiCmd.AddCommand(aiSprintPlanCmd)
}
