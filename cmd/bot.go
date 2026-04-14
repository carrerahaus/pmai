//go:build discord

package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/carrerahaus/pmai/internal/ai"
	discordbot "github.com/carrerahaus/pmai/internal/discord"
	"github.com/carrerahaus/pmai/internal/models"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var discordCmd = &cobra.Command{
	Use:   "bot",
	Short: "Run the autonomous AI PM Discord bot",
	RunE: func(cmd *cobra.Command, args []string) error {
		token := os.Getenv("DISCORD_BOT_TOKEN")
		if token == "" {
			return fmt.Errorf("DISCORD_BOT_TOKEN not set")
		}

		channelID := os.Getenv("DISCORD_CHANNEL_ID")
		guildID := os.Getenv("DISCORD_GUILD_ID")
		bossID := os.Getenv("DISCORD_BOSS_ID")

		var allowedMembers []string
		if am := os.Getenv("DISCORD_ALLOWED_MEMBERS"); am != "" {
			allowedMembers = strings.Split(am, ",")
		}

		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		bot, err := discordbot.NewBot(token, db, projectID, channelID, guildID, bossID, allowedMembers)
		if err != nil {
			return err
		}

		if err := bot.Start(); err != nil {
			return err
		}
		defer bot.Stop()

		color.Cyan("PMAI Autonomous PM Bot started")
		color.Cyan("Project: %s", cfg.ActiveProject)
		color.Cyan("Boss Discord ID: %s", bossID)
		fmt.Println("Press Ctrl+C to stop")
		fmt.Println()
		fmt.Println("Schedule:")
		fmt.Println("  Every 30min: check deadlines, follow-ups")
		fmt.Println("  Morning:     daily standup to each member")
		fmt.Println("  Evening:     daily report to boss")
		fmt.Println("  Monday AM:   weekly performance eval")

		// Run first cycle immediately
		go pmLoop(bot, projectID, bossID)

		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		<-stop

		fmt.Println("\nShutting down...")
		return nil
	},
}

// ── PM Loop ─────────────────────────────────────────────


func pmLoop(bot *discordbot.Bot, projectID int64, bossID string) {
	// Run immediately
	pmCycle(bot, projectID, bossID)

	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		pmCycle(bot, projectID, bossID)
	}
}

func pmCycle(bot *discordbot.Bot, projectID int64, bossID string) {
	now := time.Now()
	today := now.Format("2006-01-02")
	hour := now.Hour()

	p, err := db.GetProject(projectID)
	if err != nil {
		return
	}

	// 1. GitHub sync
	if p.Repo != "" {
		syncRepo(projectID, p.Repo)
	}

	// 2. Morning standup (8-10 AM, once per day)
	if hour >= 8 && hour <= 10 && db.GetState("last_standup") != today {
		sendStandups(bot, projectID)
		db.SetState("last_standup", today)
	}

	// 3. Deadline checks (every cycle)
	checkDeadlines(bot, projectID, bossID)

	// 3.5 Check expired commitments
	checkCommitments(bot, projectID)

	// 4. Follow-ups for unresponsive members
	runFollowUpsWithDiscord(bot, projectID, bossID, now)

	// 5. Evening boss report (20-22, once per day)
	if hour >= 20 && hour <= 22 && db.GetState("last_report") != today {
		sendBossReport(bot, projectID, bossID)
		db.SetState("last_report", today)
	}

	// 6. Weekly eval (Monday 9 AM)
	weekday := now.Weekday()
	week := now.Format("2006-W02")
	if weekday == time.Monday && hour >= 9 && hour <= 11 && db.GetState("last_weekly") != week {
		sendWeeklyEval(bot, projectID, bossID)
		db.SetState("last_weekly", week)
	}
}

// ── Standup ─────────────────────────────────────────────

func sendStandups(bot *discordbot.Bot, projectID int64) {
	members, _ := db.ListTeamMembers(projectID)

	for _, m := range members {
		if m.DiscordID == "" || !db.IsAvailable(m.ID, time.Now()) {
			continue
		}

		// Query tasks by Discord ID
		key := m.DiscordID
		if key == "" {
			key = m.Name
		}
		tasks, _ := db.TasksByAssignee(projectID, key)
		var taskLines []string
		for _, t := range tasks {
			due := ""
			if t.DueDate != "" {
				days := daysUntilDate(t.DueDate)
				if days <= 0 {
					due = " 🚨 VENCIDA"
				} else if days <= 2 {
					due = fmt.Sprintf(" ⚠️ %dd", days)
				}
			}
			taskLines = append(taskLines, fmt.Sprintf("• `#%d` %s [%s]%s", t.ID, t.Title, t.Status, due))
		}

		bot.SendDailyStandup(m.Name, m.DiscordID, taskLines)
	}
}

// ── Deadline Checks ─────────────────────────────────────

func checkCommitments(bot *discordbot.Bot, projectID int64) {
	expired, _ := db.ExpiredCommitments(projectID)
	for _, c := range expired {
		bot.SendDM(c.MemberDiscordID, fmt.Sprintf("Se paso el tiempo que dijiste para la tarea #%d: %s. Como vas?", c.TaskID, c.TaskTitle))
		db.MarkCommitmentReminded(c.ID)
	}
}

func checkDeadlines(bot *discordbot.Bot, projectID int64, bossID string) {
	// Only check deadlines once per day
	today := time.Now().Format("2006-01-02")
	if db.GetState("last_deadline_check") == today {
		return
	}
	db.SetState("last_deadline_check", today)

	// Overdue tasks
	overdue, _ := db.OverdueTasks(projectID)
	for _, t := range overdue {
		days := daysUntilDate(t.DueDate)
		displayName := db.DisplayName(projectID, t.Assignee)
		dayWord := "dias"
		if -days == 1 {
			dayWord = "dia"
		}
		bot.SendDM(t.Assignee, fmt.Sprintf("La tarea #%d \"%s\" vencio hace %d %s. Necesito que la completes hoy.", t.ID, t.Title, -days, dayWord))

		// Escalate to boss if overdue > 2 days
		if days <= -2 && bossID != "" {
			bot.EscalateToBoss(bossID, displayName, t.Title, t.ID,
				fmt.Sprintf("Tarea vencida hace %d %s sin completar", -days, dayWord))
		}
	}

	// Due soon (2 days)
	dueSoon, _ := db.TasksDueSoon(projectID, 2)
	for _, t := range dueSoon {
		days := daysUntilDate(t.DueDate)
		bot.SendDM(t.Assignee, fmt.Sprintf("La tarea #%d \"%s\" vence en %d dias. No te olvides.", t.ID, t.Title, days))
	}
}

// ── Follow-ups with Discord ─────────────────────────────

func runFollowUpsWithDiscord(bot *discordbot.Bot, projectID int64, bossID string, now time.Time) {
	members, _ := db.ListTeamMembers(projectID)

	apiKey := os.Getenv("GEMINI_API_KEY")
	var aiClient *ai.Client
	if apiKey != "" {
		var err error
		aiClient, err = ai.NewClient(context.Background(), apiKey)
		if err == nil {
			defer aiClient.Close()
		}
	}

	for _, member := range members {
		if !db.IsAvailable(member.ID, now) {
			continue
		}

		// Query tasks by Discord ID
		memberKey := member.DiscordID
		if memberKey == "" {
			memberKey = member.Name
		}
		tasks, _ := db.TasksByAssignee(projectID, memberKey)
		for _, task := range tasks {
			if task.Status == "done" || task.Status == "in_progress" || task.Status == "review" {
				continue
			}
			if db.IsBlocked(task.ID) {
				continue
			}

			lastMsg, _ := db.LastMessageForTask(task.ID, member.ID)
			action, msgType := shouldFollowUp(member, lastMsg, task, now)

			if action == "followup" {
				attempt := 1
				if lastMsg != nil {
					attempt = lastMsg.Attempt + 1
				}
				daysSince := 0
				if task.AssignedAt != nil {
					daysSince = int(now.Sub(*task.AssignedAt).Hours() / 24)
				}

				msg := generateFollowUp(aiClient, member, task, attempt, daysSince, msgType)
				db.SaveMessageAt(projectID, task.ID, member.ID, member.Name, msg, msgType, attempt, now)

				bot.NotifyFollowUp(member.Name, member.DiscordID, task.Title, task.ID, attempt, msg)
			}

			if action == "maxed" && bossID != "" {
				msg := fmt.Sprintf("%s no ha respondido después de 3 intentos de seguimiento", member.Name)
				bot.EscalateToBoss(bossID, member.Name, task.Title, task.ID, msg)
				// Save escalation so we don't repeat it
				db.SaveMessageAt(projectID, task.ID, member.ID, member.Name, msg, "escalation", 3, now)
			}
		}
	}
}

// ── Boss Report ─────────────────────────────────────────

func sendBossReport(bot *discordbot.Bot, projectID int64, bossID string) {
	workloads, _ := db.TeamWorkload(projectID)

	overdueRaw, _ := db.OverdueTasks(projectID)
	var overdue []discordbot.TaskInfoExported
	for _, t := range overdueRaw {
		overdue = append(overdue, discordbot.TaskInfoExported{ID: t.ID, Title: t.Title, Assignee: t.Assignee, DueDate: t.DueDate})
	}

	soonRaw, _ := db.TasksDueSoon(projectID, 3)
	var dueSoon []discordbot.TaskInfoExported
	for _, t := range soonRaw {
		dueSoon = append(dueSoon, discordbot.TaskInfoExported{ID: t.ID, Title: t.Title, Assignee: t.Assignee, DueDate: t.DueDate})
	}

	performances, _ := db.TeamPerformance(projectID)

	p, _ := db.GetProject(projectID)
	bot.SendBossReport(bossID, p.Name, workloads, overdue, dueSoon, performances)
}

// ── Weekly Eval ─────────────────────────────────────────

func sendWeeklyEval(bot *discordbot.Bot, projectID int64, bossID string) {
	performances, _ := db.TeamPerformance(projectID)
	bot.SendWeeklyEval(bossID, performances)

	// Also post to channel
	var lines []string
	for _, p := range performances {
		grade := "A"
		if p.Score < 50 {
			grade = "D"
		} else if p.Score < 65 {
			grade = "C"
		} else if p.Score < 80 {
			grade = "B"
		}
		lines = append(lines, fmt.Sprintf("%s **%s** — %s (%.0f pts)", gradeEmoji(grade), p.Member.Name, grade, p.Score))
	}
	bot.SendChannelMessage("**📋 Evaluación semanal**\n" + strings.Join(lines, "\n"))
}

func gradeEmoji(g string) string {
	switch g {
	case "A":
		return "🟢"
	case "B":
		return "🟡"
	case "C":
		return "🟠"
	default:
		return "🔴"
	}
}

func daysUntilDate(dateStr string) int {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return 999
	}
	return int(time.Until(t).Hours() / 24)
}

var _ models.TeamMember

func init() {
	discordCmd.Flags().DurationP("interval", "i", 0, "Deprecated — bot runs on smart schedule")
	rootCmd.AddCommand(discordCmd)
}
