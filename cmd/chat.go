package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/carrerahaus/pmai/internal/ai"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var chatCmd = &cobra.Command{
	Use:   "chat",
	Short: "Interactive AI PM chat session",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		apiKey := os.Getenv("GEMINI_API_KEY")
		if apiKey == "" {
			return fmt.Errorf("GEMINI_API_KEY not set")
		}

		client, err := ai.NewClient(context.Background(), apiKey)
		if err != nil {
			return err
		}
		defer client.Close()

		projectCtx, _ := db.ProjectSummary(projectID)
		session := client.StartChat(projectCtx)

		color.Cyan("PMAI Chat — type /help for commands, /quit to exit")
		color.Cyan("Project: %s", cfg.ActiveProject)
		fmt.Println()

		scanner := bufio.NewScanner(os.Stdin)
		for {
			color.New(color.FgGreen, color.Bold).Print("you> ")
			if !scanner.Scan() {
				break
			}
			input := strings.TrimSpace(scanner.Text())
			if input == "" {
				continue
			}

			// Handle slash commands
			if strings.HasPrefix(input, "/") {
				if handleChatCommand(input, projectID) {
					continue
				}
				if input == "/quit" || input == "/exit" {
					fmt.Println("Bye!")
					return nil
				}
			}

			// Send to AI
			resp, err := session.Send(context.Background(), input)
			if err != nil {
				color.Red("Error: %v", err)
				continue
			}

			fmt.Println()
			color.Cyan("pmai> ")
			fmt.Println(resp)
			fmt.Println()

			// Check for suggested actions
			actions := ai.ParseActions(resp)
			if len(actions) > 0 {
				for _, action := range actions {
					executeChatAction(action, projectID)
				}
			}
		}
		return nil
	},
}

func handleChatCommand(input string, projectID int64) bool {
	switch input {
	case "/help":
		fmt.Println("  /status   — show dashboard")
		fmt.Println("  /board    — show sprint board")
		fmt.Println("  /team     — show team")
		fmt.Println("  /tasks    — show task list")
		fmt.Println("  /workload — show team workload")
		fmt.Println("  /risks    — show open risks")
		fmt.Println("  /quit     — exit chat")
		return true
	case "/status":
		dashboardCmd.RunE(nil, nil)
		return true
	case "/board":
		sprintBoardCmd.RunE(nil, nil)
		return true
	case "/team":
		teamListCmd.RunE(nil, nil)
		return true
	case "/tasks":
		taskListCmd.RunE(nil, nil)
		return true
	case "/workload":
		printWorkload(projectID)
		return true
	case "/risks":
		risks, _ := db.ListRisks(projectID, "open")
		for _, r := range risks {
			fmt.Printf("  [%s/%s] %s — %s\n", r.Impact, r.Likelihood, r.Title, r.Mitigation)
		}
		return true
	}
	return false
}

func executeChatAction(action ai.Action, projectID int64) {
	color.Yellow("  Suggested: %s %v", action.Type, action.Params)

	fmt.Print("  Execute? [y/n]: ")
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return
	}
	if strings.ToLower(strings.TrimSpace(scanner.Text())) != "y" {
		fmt.Println("  Skipped.")
		return
	}

	switch action.Type {
	case "create_task":
		est, _ := strconv.Atoi(action.Params["estimate"])
		t, err := db.CreateTask(projectID, action.Params["title"], "", action.Params["priority"],
			action.Params["complexity"], est, "", action.Params["assignee"], nil)
		if err == nil {
			color.Green("  Created task #%d: %s", t.ID, t.Title)
		}
	case "move_task":
		id, _ := strconv.ParseInt(action.Params["id"], 10, 64)
		if err := db.UpdateTaskStatus(id, action.Params["status"]); err == nil {
			color.Green("  Moved task #%d to %s", id, action.Params["status"])
		}
	case "assign_task":
		id, _ := strconv.ParseInt(action.Params["id"], 10, 64)
		if err := db.AssignTask(id, action.Params["assignee"]); err == nil {
			color.Green("  Assigned task #%d to %s", id, action.Params["assignee"])
		}
	case "add_risk":
		r, err := db.AddRisk(projectID, action.Params["title"], action.Params["impact"], action.Params["likelihood"], "", "")
		if err == nil {
			color.Green("  Added risk #%d: %s", r.ID, r.Title)
		}
	case "add_decision":
		d, err := db.AddDecision(projectID, action.Params["title"], "", action.Params["decision"], action.Params["by"])
		if err == nil {
			color.Green("  Recorded decision #%d: %s", d.ID, d.Title)
		}
	default:
		color.Yellow("  Unknown action type: %s", action.Type)
	}
}

func printWorkload(projectID int64) {
	workloads, err := db.TeamWorkload(projectID)
	if err != nil {
		return
	}
	fmt.Printf("  %-20s %-6s %-6s %-8s %s\n", "NAME", "TASKS", "POINTS", "HRS/WK", "LOAD")
	for _, w := range workloads {
		load := "OK"
		if w.LoadScore > 1.5 {
			load = color.RedString("OVERLOADED")
		} else if w.LoadScore > 1.0 {
			load = color.YellowString("HIGH")
		} else if w.OpenTasks == 0 {
			load = color.HiBlackString("IDLE")
		}
		fmt.Printf("  %-20s %-6d %-6d %-8d %s\n", w.Member.Name, w.OpenTasks, w.TotalPoints, w.HoursPerWeek, load)
	}
}

func init() {
	rootCmd.AddCommand(chatCmd)
}
