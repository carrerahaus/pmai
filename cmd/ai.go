package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/carrerahaus/pmai/internal/ai"
)

var aiCmd = &cobra.Command{
	Use:   "ai",
	Short: "AI-powered product management commands (Gemini)",
}

func getAIClient() (*ai.Client, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY not set. Add it to .env or export it")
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
	Short: "Generate a PRD from a brief description",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		ctx := context.Background()
		projectCtx, _ := getProjectContext() // OK if no project context

		color.Cyan("Generating PRD...")
		result, err := client.PRD(ctx, args[0], projectCtx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiBreakdownCmd = &cobra.Command{
	Use:   "breakdown <feature>",
	Short: "Break a feature into actionable tasks",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		ctx := context.Background()
		projectCtx, _ := getProjectContext()

		color.Cyan("Breaking down feature...")
		result, err := client.Breakdown(ctx, args[0], projectCtx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiPrioritizeCmd = &cobra.Command{
	Use:   "prioritize",
	Short: "Get AI prioritization recommendations for backlog",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		projectCtx, err := getProjectContext()
		if err != nil {
			return err
		}

		ctx := context.Background()
		color.Cyan("Analyzing backlog...")
		result, err := client.Prioritize(ctx, projectCtx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiReportCmd = &cobra.Command{
	Use:   "report",
	Short: "Generate a project status report",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		projectCtx, err := getProjectContext()
		if err != nil {
			return err
		}

		ctx := context.Background()
		color.Cyan("Generating report...")
		result, err := client.Report(ctx, projectCtx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiRiskCmd = &cobra.Command{
	Use:   "risk",
	Short: "AI risk assessment for current project",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		projectCtx, err := getProjectContext()
		if err != nil {
			return err
		}

		ctx := context.Background()
		color.Cyan("Assessing risks...")
		result, err := client.Risk(ctx, projectCtx)
		if err != nil {
			return err
		}
		fmt.Println(result)
		return nil
	},
}

var aiStandupCmd = &cobra.Command{
	Use:   "standup",
	Short: "Generate a standup summary",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getAIClient()
		if err != nil {
			return err
		}
		defer client.Close()

		projectCtx, err := getProjectContext()
		if err != nil {
			return err
		}

		ctx := context.Background()
		color.Cyan("Generating standup...")
		result, err := client.Standup(ctx, projectCtx)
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
}
