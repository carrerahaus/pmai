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
	Short: "Run the Discord bot with slash commands and notifications",
	RunE: func(cmd *cobra.Command, args []string) error {
		token := os.Getenv("DISCORD_BOT_TOKEN")
		if token == "" {
			return fmt.Errorf("DISCORD_BOT_TOKEN not set in .env")
		}

		channelID := os.Getenv("DISCORD_CHANNEL_ID")
		guildID := os.Getenv("DISCORD_GUILD_ID")

		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		bot, err := discordbot.NewBot(token, db, projectID, channelID, guildID)
		if err != nil {
			return err
		}

		if err := bot.Start(); err != nil {
			return err
		}
		defer bot.Stop()

		color.Cyan("PMAI Discord Bot started")
		color.Cyan("Project: %s", cfg.ActiveProject)
		if channelID != "" {
			color.Cyan("Channel: %s", channelID)
		}
		fmt.Println("Press Ctrl+C to stop")

		// Start coordination loop alongside the bot
		interval, _ := cmd.Flags().GetDuration("interval")
		if interval > 0 {
			go runDiscordCoordination(bot, projectID, interval)
		}

		// Wait for interrupt
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		<-stop

		fmt.Println("\nShutting down...")
		return nil
	},
}

func runDiscordCoordination(bot *discordbot.Bot, projectID int64, interval time.Duration) {
	// Run immediately
	runDiscordCycle(bot, projectID)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		runDiscordCycle(bot, projectID)
	}
}

func runDiscordCycle(bot *discordbot.Bot, projectID int64) {
	now := time.Now()

	p, err := db.GetProject(projectID)
	if err != nil {
		return
	}

	// Sync GitHub
	if p.Repo != "" {
		syncRepo(projectID, p.Repo)
	}

	// Follow-ups with Discord notifications
	members, err := db.ListTeamMembers(projectID)
	if err != nil {
		return
	}

	apiKey := os.Getenv("GEMINI_API_KEY")
	var aiClient *ai.Client
	if apiKey != "" {
		aiClient, err = ai.NewClient(context.Background(), apiKey)
		if err == nil {
			defer aiClient.Close()
		}
	}

	for _, member := range members {
		if !db.IsAvailable(member.ID, now) {
			continue
		}

		tasks, _ := db.TasksByAssignee(projectID, member.Name)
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

				// Send via Discord
				discordID := bot.GetMemberDiscordID(member.Name)
				bot.NotifyFollowUp(member.Name, discordID, task.Title, task.ID, attempt, msg)
			}
		}
	}

	// AI coordination analysis → Discord
	if aiClient != nil {
		projectCtx, _ := db.ProjectSummary(projectID)
		msgs, _ := db.MessagesForProject(projectID)
		var msgHistory string
		for _, m := range msgs {
			msgHistory += fmt.Sprintf("[%s] %s->%s (#%d): %s\n",
				m.MsgType, m.SentAt.Format("Jan 2"), m.MemberName, m.TaskID, truncate(m.Content, 60))
		}

		var activityLines []string
		for _, member := range members {
			tasks, _ := db.TasksByAssignee(projectID, member.Name)
			if len(tasks) == 0 {
				activityLines = append(activityLines, member.Name+": idle")
			} else {
				for _, t := range tasks {
					activityLines = append(activityLines, fmt.Sprintf("%s: %s on #%d", member.Name, t.Status, t.ID))
				}
			}
		}

		analysis, err := aiClient.CoordinationAnalysis(
			context.Background(), projectCtx,
			strings.Join(activityLines, "\n"), msgHistory)
		if err == nil {
			bot.NotifyCoordinationReport(analysis)
		}
	}
}

// Import models for the shouldFollowUp function reference
var _ models.TeamMember

func init() {
	discordCmd.Flags().DurationP("interval", "i", 4*time.Hour, "Coordination interval (0 to disable)")
	rootCmd.AddCommand(discordCmd)
}
