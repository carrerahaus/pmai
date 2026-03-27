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
	Short:   "Run AI coordination cycle: sync, follow-up, check-in scheduling",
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

		// Step 2: Follow-ups
		runFollowUps(projectID, time.Now())

		return nil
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

	for _, member := range members {
		// Check availability
		available := db.IsAvailable(member.ID, now)
		if !available {
			fmt.Printf("  %s %s: off schedule / day off — skipping\n",
				color.HiBlackString("--"), member.Name)
			activityLines = append(activityLines, fmt.Sprintf("%s: unavailable (off schedule or day off)", member.Name))
			continue
		}

		tasks, err := db.TasksByAssignee(projectID, member.Name)
		if err != nil {
			continue
		}

		if len(tasks) == 0 {
			fmt.Printf("  %s: no open tasks\n", member.Name)
			activityLines = append(activityLines, fmt.Sprintf("%s: idle", member.Name))
			continue
		}

		for _, task := range tasks {
			if task.Status == "done" {
				continue
			}

			// Skip blocked tasks — follow up on the blocker instead
			if db.IsBlocked(task.ID) {
				blockers, _ := db.GetBlockers(task.ID)
				names := []string{}
				for _, b := range blockers {
					names = append(names, fmt.Sprintf("#%d", b.ID))
				}
				fmt.Printf("  %s %s: task #%d blocked by %s\n",
					color.RedString("BL"), member.Name, task.ID, strings.Join(names, ", "))
				activityLines = append(activityLines,
					fmt.Sprintf("%s: task #%d blocked by %s", member.Name, task.ID, strings.Join(names, ",")))
				continue
			}

			lastMsg, _ := db.LastMessageForTask(task.ID, member.ID)

			// Use working hours for follow-up timing
			action, msgType := shouldFollowUp(member, lastMsg, task, now)

			switch action {
			case "ok":
				fmt.Printf("  %s %s: on track with #%d %q\n",
					color.GreenString("OK"), member.Name, task.ID, task.Title)
				activityLines = append(activityLines,
					fmt.Sprintf("%s: on track with task #%d", member.Name, task.ID))

			case "wait":
				fmt.Printf("  %s %s: waiting (%s responder, %s skill)\n",
					color.YellowString("WAIT"), member.Name, member.ResponsePattern, member.SkillLevel)
				activityLines = append(activityLines,
					fmt.Sprintf("%s: waiting, within expected window", member.Name))

			case "followup":
				attempt := 1
				if lastMsg != nil {
					attempt = lastMsg.Attempt + 1
				}
				daysSince := 0
				if task.AssignedAt != nil {
					daysSince = int(now.Sub(*task.AssignedAt).Hours() / 24)
				}

				fmt.Printf("  %s %s: follow-up on #%d %q (attempt %d, %s)\n",
					color.RedString(">>"), member.Name, task.ID, task.Title, attempt, msgType)

				msg := generateFollowUp(aiClient, member, task, attempt, daysSince, msgType)
				fmt.Printf("     %s\n\n", color.HiBlackString(msg))

				db.SaveMessageAt(projectID, task.ID, member.ID, member.Name, msg, msgType, attempt, now)

			case "maxed":
				fmt.Printf("  %s %s: MAX FOLLOW-UPS on #%d — needs escalation/reassignment\n",
					color.RedString("!!"), member.Name, task.ID)
				activityLines = append(activityLines,
					fmt.Sprintf("ESCALATION: %s unresponsive on #%d after 3 attempts", member.Name, task.ID))
				db.SaveMessageAt(projectID, task.ID, member.ID, member.Name,
					fmt.Sprintf("Escalation: %s unresponsive on #%d", member.Name, task.ID),
					"escalation", 3, now)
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
			msgHistory += fmt.Sprintf("[%s] %s to %s (#%d, attempt %d): %s\n",
				m.MsgType, m.SentAt.Format("Jan 2"), m.MemberName, m.TaskID, m.Attempt,
				truncate(m.Content, 80))
		}

		analysis, err := aiClient.CoordinationAnalysis(
			context.Background(), projectCtx,
			strings.Join(activityLines, "\n"), msgHistory)
		if err == nil {
			fmt.Println(analysis)
		}

		// Step 4: Check-in scheduling
		fmt.Println()
		upcoming, _ := db.UpcomingCheckIn(projectID)
		if upcoming == nil {
			color.Cyan("Check-in Scheduling")
			resp, err := aiClient.ShouldScheduleCheckIn(
				context.Background(), projectCtx, strings.Join(activityLines, "\n"))
			if err == nil {
				fmt.Println(resp)

				if strings.HasPrefix(strings.TrimSpace(resp), "SCHEDULE") {
					// Find overlapping time slot
					var memberIDs []int64
					members, _ := db.ListTeamMembers(projectID)
					for _, m := range members {
						memberIDs = append(memberIDs, m.ID)
					}
					slot, _ := db.FindOverlappingSlot(memberIDs, now, 15)

					attendeeNames := []string{}
					for _, m := range members {
						attendeeNames = append(attendeeNames, m.Name)
					}

					ci, err := db.CreateCheckIn(projectID,
						"Team Sync", slot, 15,
						strings.Join(attendeeNames, ", "),
						"AI-generated based on coordination analysis",
						resp)
					if err == nil {
						color.Green("\nScheduled check-in #%d at %s (%dm)",
							ci.ID, ci.ScheduledAt.Format("Jan 2 15:04"), ci.Duration)
					}
				}
			}
		} else {
			fmt.Printf("Next check-in already scheduled: #%d at %s\n",
				upcoming.ID, upcoming.ScheduledAt.Format("Jan 2 15:04"))
		}
	}

	return nil
}

func shouldFollowUp(member models.TeamMember, lastMsg *models.Message, task models.Task, now time.Time) (string, string) {
	if task.Status == "in_progress" || task.Status == "review" {
		return "ok", ""
	}

	var since time.Time
	attempt := 0

	if lastMsg != nil {
		since = lastMsg.SentAt
		attempt = lastMsg.Attempt
		if lastMsg.AcknowledgedAt != nil {
			return "ok", ""
		}
	} else if task.AssignedAt != nil {
		since = *task.AssignedAt
	} else {
		since = task.CreatedAt
	}

	if attempt >= 3 {
		// Already escalated — don't spam
		if lastMsg != nil && lastMsg.MsgType == "escalation" {
			return "wait", ""
		}
		return "maxed", ""
	}

	// Use working hours if schedule available
	elapsedHours := db.WorkingHoursSince(member.ID, since)

	// Thresholds in working hours
	var threshold float64
	switch member.ResponsePattern {
	case "fast":
		threshold = 8 // 1 work day
	case "normal":
		threshold = 16 // 2 work days
	case "slow":
		threshold = 24 // 3 work days
	case "unresponsive":
		threshold = 8
	default:
		threshold = 16
	}

	// Give more time each round
	threshold += float64(attempt) * 8

	// Junior members get more time on complex tasks
	if member.SkillLevel == "junior" && (task.Complexity == "complex" || task.Complexity == "expert") {
		threshold *= 1.5
	}

	if elapsedHours >= threshold {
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
			member.Name, member.Role, task.Title, task.Priority,
			attempt, daysSince, member.ResponsePattern)
		if err == nil {
			return strings.TrimSpace(msg)
		}
	}

	switch msgType {
	case "reminder":
		return fmt.Sprintf("Hi %s, checking in on #%d \"%s\". Need anything?", member.Name, task.ID, task.Title)
	case "followup":
		return fmt.Sprintf("%s, following up on #%d \"%s\". Could you share a status update?", member.Name, task.ID, task.Title)
	case "escalation":
		return fmt.Sprintf("%s, #%d \"%s\" needs attention for the sprint. Can we chat or should I reassign?", member.Name, task.ID, task.Title)
	default:
		return fmt.Sprintf("Hi %s, how's #%d going?", member.Name, task.ID)
	}
}

func init() {
	rootCmd.AddCommand(coordinateCmd)
}
