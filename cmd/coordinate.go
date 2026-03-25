package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/carrerahaus/pmai/internal/ai"
	"github.com/carrerahaus/pmai/internal/models"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var coordinateCmd = &cobra.Command{
	Use:     "coordinate",
	Aliases: []string{"coord"},
	Short:   "Run AI coordination cycle: sync, follow-up, recommend",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		p, err := db.GetProject(projectID)
		if err != nil {
			return err
		}

		color.Cyan("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		color.Cyan("  Coordination Cycle: %s", p.Name)
		color.Cyan("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		fmt.Println()

		// Step 1: Sync GitHub
		if p.Repo != "" {
			syncRepo(projectID, p.Repo)
			fmt.Println()
		}

		// Step 2: Check team status
		return runFollowUps(projectID, time.Now())
	},
}

func runFollowUps(projectID int64, now time.Time) error {
	members, err := db.ListTeamMembers(projectID)
	if err != nil {
		return err
	}

	if len(members) == 0 {
		fmt.Println("No team members to coordinate.")
		return nil
	}

	color.Cyan("Team Status Check")
	fmt.Println()

	apiKey := os.Getenv("GEMINI_API_KEY")
	var aiClient *ai.Client
	if apiKey != "" {
		aiClient, err = ai.NewClient(context.Background(), apiKey)
		if err == nil {
			defer aiClient.Close()
		}
	}

	var activityLines []string
	var followUpActions []string

	for _, member := range members {
		tasks, err := db.TasksByAssignee(projectID, member.Name)
		if err != nil {
			continue
		}

		if len(tasks) == 0 {
			fmt.Printf("  %s: no open tasks\n", member.Name)
			activityLines = append(activityLines, fmt.Sprintf("%s: idle, no tasks assigned", member.Name))
			continue
		}

		for _, task := range tasks {
			if task.Status == "done" {
				continue
			}

			lastMsg, _ := db.LastMessageForTask(task.ID, member.ID)

			action, msgType := shouldFollowUp(member, lastMsg, task, now)

			switch action {
			case "ok":
				fmt.Printf("  %s %s: on track with #%d %q\n",
					color.GreenString("OK"), member.Name, task.ID, task.Title)
				activityLines = append(activityLines,
					fmt.Sprintf("%s: on track with task #%d", member.Name, task.ID))

			case "wait":
				fmt.Printf("  %s %s: waiting (within expected window for %s responder)\n",
					color.YellowString("WAIT"), member.Name, member.ResponsePattern)
				activityLines = append(activityLines,
					fmt.Sprintf("%s: no activity yet, but within their normal response window", member.Name))

			case "followup":
				attempt := 1
				if lastMsg != nil {
					attempt = lastMsg.Attempt + 1
				}

				daysSince := 0
				if task.AssignedAt != nil {
					daysSince = int(now.Sub(*task.AssignedAt).Hours() / 24)
				}

				fmt.Printf("  %s %s: needs follow-up on #%d %q (attempt %d, type: %s)\n",
					color.RedString(">>"), member.Name, task.ID, task.Title, attempt, msgType)

				// Generate follow-up message
				msg := generateFollowUp(aiClient, member, task, attempt, daysSince, msgType)
				fmt.Printf("     %s\n\n", color.HiBlackString(msg))

				// Save the message
				db.SaveMessageAt(projectID, task.ID, member.ID, member.Name, msg, msgType, attempt, now)

				followUpActions = append(followUpActions,
					fmt.Sprintf("Sent %s to %s about task #%d (attempt %d)", msgType, member.Name, task.ID, attempt))

			case "maxed":
				fmt.Printf("  %s %s: MAX FOLLOW-UPS reached for #%d %q — needs escalation\n",
					color.RedString("!!"), member.Name, task.ID, task.Title)
				followUpActions = append(followUpActions,
					fmt.Sprintf("ESCALATION NEEDED: %s unresponsive on task #%d after 3 attempts", member.Name, task.ID))
			}
		}
	}

	// Step 3: AI coordination analysis
	if aiClient != nil {
		fmt.Println()
		color.Cyan("AI Coordination Analysis")
		fmt.Println()

		projectCtx, _ := db.ProjectSummary(projectID)
		msgs, _ := db.MessagesForProject(projectID)
		var msgHistory string
		for _, m := range msgs {
			msgHistory += fmt.Sprintf("[%s] %s to %s (task #%d, attempt %d): %s\n",
				m.MsgType, m.SentAt.Format("Jan 2"), m.MemberName, m.TaskID, m.Attempt,
				truncate(m.Content, 80))
		}

		analysis, err := aiClient.CoordinationAnalysis(
			context.Background(),
			projectCtx,
			strings.Join(activityLines, "\n"),
			msgHistory,
		)
		if err == nil {
			fmt.Println(analysis)
		} else {
			color.Red("  AI analysis unavailable: %v", err)
		}
	}

	return nil
}

type followUpDecision struct {
	action  string // ok, wait, followup, maxed
	msgType string // reminder, followup, escalation
}

func shouldFollowUp(member models.TeamMember, lastMsg *models.Message, task models.Task, now time.Time) (string, string) {
	// Task is actively being worked on
	if task.Status == "in_progress" || task.Status == "review" {
		return "ok", ""
	}

	// Determine reference time and attempt count
	var since time.Time
	attempt := 0

	if lastMsg != nil {
		since = lastMsg.SentAt
		attempt = lastMsg.Attempt

		// If acknowledged, they're engaged
		if lastMsg.AcknowledgedAt != nil {
			return "ok", ""
		}
	} else if task.AssignedAt != nil {
		since = *task.AssignedAt
	} else {
		since = task.CreatedAt
	}

	// Max 3 follow-ups
	if attempt >= 3 {
		return "maxed", ""
	}

	elapsed := now.Sub(since)

	// Thresholds based on response pattern
	var threshold time.Duration
	switch member.ResponsePattern {
	case "fast":
		threshold = 24 * time.Hour
	case "normal":
		threshold = 48 * time.Hour
	case "slow":
		threshold = 72 * time.Hour
	case "unresponsive":
		threshold = 24 * time.Hour
	default:
		threshold = 48 * time.Hour
	}

	// Scale threshold for higher attempts (give more time each round)
	threshold = threshold + time.Duration(attempt)*12*time.Hour

	if elapsed >= threshold {
		msgType := "reminder"
		if attempt >= 1 {
			msgType = "followup"
		}
		if attempt >= 2 {
			msgType = "escalation"
		}
		return "followup", msgType
	}

	return "wait", ""
}

func generateFollowUp(aiClient *ai.Client, member models.TeamMember, task models.Task, attempt, daysSince int, msgType string) string {
	if aiClient != nil {
		msg, err := aiClient.FollowUp(
			context.Background(),
			member.Name, member.Role,
			task.Title, task.Priority,
			attempt, daysSince,
			member.ResponsePattern,
		)
		if err == nil {
			return strings.TrimSpace(msg)
		}
	}

	// Fallback if AI unavailable
	switch msgType {
	case "reminder":
		return fmt.Sprintf("Hi %s, just checking in on task #%d \"%s\". Let me know if you need anything!", member.Name, task.ID, task.Title)
	case "followup":
		return fmt.Sprintf("%s, wanted to follow up on task #%d \"%s\". Could you share a quick status update?", member.Name, task.ID, task.Title)
	case "escalation":
		return fmt.Sprintf("%s, task #%d \"%s\" needs attention for the sprint. I'd like to help — can we chat about it or should I reassign?", member.Name, task.ID, task.Title)
	default:
		return fmt.Sprintf("Hi %s, how's task #%d going?", member.Name, task.ID)
	}
}

func init() {
	rootCmd.AddCommand(coordinateCmd)
}
