package discord

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/carrerahaus/pmai/internal/store"
)

type Bot struct {
	session   *discordgo.Session
	store     *store.Store
	projectID int64
	channelID string
	guildID   string
	ready     chan struct{}
}

func NewBot(token string, s *store.Store, projectID int64, channelID, guildID string) (*Bot, error) {
	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("failed to create discord session: %w", err)
	}

	bot := &Bot{
		session:   dg,
		store:     s,
		projectID: projectID,
		channelID: channelID,
		guildID:   guildID,
		ready:     make(chan struct{}),
	}

	dg.AddHandler(bot.interactionHandler)
	dg.AddHandler(func(s *discordgo.Session, r *discordgo.Ready) {
		log.Printf("Discord bot logged in as %s#%s", r.User.Username, r.User.Discriminator)
		bot.registerCommands()
		close(bot.ready)
	})
	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentDirectMessages

	return bot, nil
}

func (b *Bot) Start() error {
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("failed to open discord connection: %w", err)
	}

	// Wait for ready
	<-b.ready
	return nil
}

func (b *Bot) Stop() {
	b.session.Close()
}

func (b *Bot) Session() *discordgo.Session {
	return b.session
}

// ── Slash Commands Registration ─────────────────────────

func (b *Bot) registerCommands() {
	commands := []*discordgo.ApplicationCommand{
		{
			Name:        "status",
			Description: "Show project dashboard",
		},
		{
			Name:        "tasks",
			Description: "List current tasks",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "status",
					Description: "Filter by status",
					Required:    false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "backlog", Value: "backlog"},
						{Name: "todo", Value: "todo"},
						{Name: "in_progress", Value: "in_progress"},
						{Name: "review", Value: "review"},
						{Name: "done", Value: "done"},
					},
				},
			},
		},
		{
			Name:        "board",
			Description: "Show sprint board",
		},
		{
			Name:        "team",
			Description: "Show team overview",
		},
		{
			Name:        "task-create",
			Description: "Create a new task",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "title", Description: "Task title", Required: true},
				{
					Type: discordgo.ApplicationCommandOptionString, Name: "priority", Description: "Priority", Required: false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "low", Value: "low"},
						{Name: "medium", Value: "medium"},
						{Name: "high", Value: "high"},
						{Name: "critical", Value: "critical"},
					},
				},
				{Type: discordgo.ApplicationCommandOptionString, Name: "assignee", Description: "Assignee name", Required: false},
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "estimate", Description: "Story points", Required: false},
			},
		},
		{
			Name:        "task-move",
			Description: "Move a task to a new status",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "id", Description: "Task ID", Required: true},
				{
					Type: discordgo.ApplicationCommandOptionString, Name: "status", Description: "New status", Required: true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "backlog", Value: "backlog"},
						{Name: "todo", Value: "todo"},
						{Name: "in_progress", Value: "in_progress"},
						{Name: "review", Value: "review"},
						{Name: "done", Value: "done"},
					},
				},
			},
		},
		{
			Name:        "workload",
			Description: "Show team workload",
		},
	}

	appID := b.session.State.User.ID
	guildID := b.guildID // guild-specific = instant, global = up to 1h delay

	for _, cmd := range commands {
		_, err := b.session.ApplicationCommandCreate(appID, guildID, cmd)
		if err != nil {
			log.Printf("failed to register command %s: %v", cmd.Name, err)
		} else {
			log.Printf("registered command: /%s", cmd.Name)
		}
	}
}

// ── Interaction Handler ─────────────────────────────────

func (b *Bot) interactionHandler(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	data := i.ApplicationCommandData()

	switch data.Name {
	case "status":
		b.cmdStatus(s, i)
	case "tasks":
		b.cmdTasks(s, i)
	case "board":
		b.cmdBoard(s, i)
	case "team":
		b.cmdTeam(s, i)
	case "task-create":
		b.cmdTaskCreate(s, i)
	case "task-move":
		b.cmdTaskMove(s, i)
	case "workload":
		b.cmdWorkload(s, i)
	}
}

// ── Command Implementations ─────────────────────────────

func (b *Bot) cmdStatus(s *discordgo.Session, i *discordgo.InteractionCreate) {
	project, _ := b.store.GetProject(b.projectID)
	counts, _ := b.store.CountTasksByStatus(b.projectID)
	sprint, _ := b.store.GetActiveSprint(b.projectID)
	risks, _ := b.store.ListRisks(b.projectID, "open")
	milestones, _ := b.store.ListMilestones(b.projectID)

	total := 0
	for _, c := range counts {
		total += c
	}
	done := counts["done"]
	pct := 0
	if total > 0 {
		pct = (done * 100) / total
	}

	taskSummary := fmt.Sprintf("```\nBacklog:     %d\nTodo:        %d\nIn Progress: %d\nReview:      %d\nDone:        %d\n─────────────\nTotal:       %d (%d%% done)\n```",
		counts["backlog"], counts["todo"], counts["in_progress"], counts["review"], counts["done"], total, pct)

	fields := []*discordgo.MessageEmbedField{
		{Name: "Tasks", Value: taskSummary, Inline: false},
	}

	if sprint != nil {
		donePts, totalPts := b.store.SprintVelocity(sprint.ID)
		sprintPct := 0
		if totalPts > 0 {
			sprintPct = (donePts * 100) / totalPts
		}
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:   "Sprint: " + sprint.Name,
			Value:  fmt.Sprintf("%d/%d pts (%d%%) · %s → %s", donePts, totalPts, sprintPct, sprint.StartDate, sprint.EndDate),
			Inline: false,
		})
	}

	if len(risks) > 0 {
		var riskLines []string
		for _, r := range risks {
			riskLines = append(riskLines, fmt.Sprintf("⚠ [%s] %s", r.Impact, r.Title))
		}
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  fmt.Sprintf("Open Risks (%d)", len(risks)),
			Value: strings.Join(riskLines, "\n"),
		})
	}

	if len(milestones) > 0 {
		var msLines []string
		for _, m := range milestones {
			if m.Status == "active" {
				days := daysUntil(m.TargetDate)
				msLines = append(msLines, fmt.Sprintf("📌 %s — %s (%dd)", m.Title, m.TargetDate, days))
			}
		}
		if len(msLines) > 0 {
			fields = append(fields, &discordgo.MessageEmbedField{
				Name:  "Milestones",
				Value: strings.Join(msLines, "\n"),
			})
		}
	}

	embed := &discordgo.MessageEmbed{
		Title:  "📊 " + project.Name + " Dashboard",
		Color:  0x06B6D4,
		Fields: fields,
		Footer: &discordgo.MessageEmbedFooter{Text: "PMAI · " + time.Now().Format("Jan 2 15:04")},
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdTasks(s *discordgo.Session, i *discordgo.InteractionCreate) {
	status := ""
	for _, opt := range i.ApplicationCommandData().Options {
		if opt.Name == "status" {
			status = opt.StringValue()
		}
	}

	tasks, _ := b.store.ListTasks(b.projectID, status, "", nil)

	if len(tasks) == 0 {
		respond(s, i, "No tasks found.")
		return
	}

	var lines []string
	for _, t := range tasks {
		blocked := ""
		if b.store.IsBlocked(t.ID) {
			blocked = " 🔴 BLOCKED"
		}
		lines = append(lines, fmt.Sprintf("`#%d` **%s** [%s · %s · %dpts] @%s%s",
			t.ID, t.Title, t.Status, t.Priority, t.Estimate, t.Assignee, blocked))
	}

	// Discord has 4096 char limit for embed description
	desc := strings.Join(lines, "\n")
	if len(desc) > 4000 {
		desc = desc[:4000] + "\n..."
	}

	embed := &discordgo.MessageEmbed{
		Title:       "📋 Tasks",
		Description: desc,
		Color:       0x06B6D4,
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdBoard(s *discordgo.Session, i *discordgo.InteractionCreate) {
	sprint, _ := b.store.GetActiveSprint(b.projectID)
	if sprint == nil {
		respond(s, i, "No active sprint.")
		return
	}

	tasks, _ := b.store.TasksForSprint(sprint.ID)
	columns := map[string][]string{}
	for _, t := range tasks {
		label := fmt.Sprintf("`#%d` %s", t.ID, trunc(t.Title, 25))
		columns[t.Status] = append(columns[t.Status], label)
	}

	var fields []*discordgo.MessageEmbedField
	for _, col := range []string{"backlog", "todo", "in_progress", "review", "done"} {
		items := columns[col]
		val := "_empty_"
		if len(items) > 0 {
			val = strings.Join(items, "\n")
		}
		name := strings.ReplaceAll(col, "_", " ")
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:   fmt.Sprintf("%s (%d)", strings.ToUpper(name), len(items)),
			Value:  val,
			Inline: true,
		})
	}

	donePts, totalPts := b.store.SprintVelocity(sprint.ID)

	embed := &discordgo.MessageEmbed{
		Title:  "🏃 " + sprint.Name,
		Color:  0x06B6D4,
		Fields: fields,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("%d/%d pts · %s → %s", donePts, totalPts, sprint.StartDate, sprint.EndDate),
		},
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdTeam(s *discordgo.Session, i *discordgo.InteractionCreate) {
	workloads, _ := b.store.TeamWorkload(b.projectID)

	var lines []string
	for _, w := range workloads {
		load := "🟢 OK"
		if w.LoadScore > 1.5 {
			load = "🔴 OVERLOADED"
		} else if w.LoadScore > 1.0 {
			load = "🟡 HIGH"
		} else if w.OpenTasks == 0 {
			load = "⚪ IDLE"
		}

		avail := "🟢"
		if !b.store.IsAvailable(w.Member.ID, time.Now()) {
			avail = "🔴"
		}

		lines = append(lines, fmt.Sprintf("%s **%s** · %s · %s\n   %d tasks · %d pts · %dh/wk · %s",
			avail, w.Member.Name, w.Member.Role, w.Member.SkillLevel,
			w.OpenTasks, w.TotalPoints, w.HoursPerWeek, load))
	}

	embed := &discordgo.MessageEmbed{
		Title:       "👥 Team",
		Description: strings.Join(lines, "\n\n"),
		Color:       0x06B6D4,
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdTaskCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	opts := i.ApplicationCommandData().Options
	title := ""
	priority := "medium"
	assignee := ""
	estimate := 0

	for _, opt := range opts {
		switch opt.Name {
		case "title":
			title = opt.StringValue()
		case "priority":
			priority = opt.StringValue()
		case "assignee":
			assignee = opt.StringValue()
		case "estimate":
			estimate = int(opt.IntValue())
		}
	}

	t, err := b.store.CreateTask(b.projectID, title, "", priority, "moderate", estimate, "", assignee, nil)
	if err != nil {
		respond(s, i, "Failed: "+err.Error())
		return
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("✅ Created Task #%d", t.ID),
		Description: t.Title,
		Color:       0x10B981,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Priority", Value: priority, Inline: true},
			{Name: "Estimate", Value: fmt.Sprintf("%d pts", estimate), Inline: true},
			{Name: "Assignee", Value: assigneeOrNone(assignee), Inline: true},
		},
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdTaskMove(s *discordgo.Session, i *discordgo.InteractionCreate) {
	opts := i.ApplicationCommandData().Options
	var taskID int64
	var status string

	for _, opt := range opts {
		switch opt.Name {
		case "id":
			taskID = opt.IntValue()
		case "status":
			status = opt.StringValue()
		}
	}

	task, err := b.store.GetTask(taskID)
	if err != nil {
		respond(s, i, fmt.Sprintf("Task #%d not found.", taskID))
		return
	}

	oldStatus := task.Status
	if err := b.store.UpdateTaskStatus(taskID, status); err != nil {
		respond(s, i, "Failed: "+err.Error())
		return
	}

	embed := &discordgo.MessageEmbed{
		Title: fmt.Sprintf("📦 Task #%d Moved", taskID),
		Description: fmt.Sprintf("**%s**\n%s → %s",
			task.Title,
			strings.ReplaceAll(oldStatus, "_", " "),
			strings.ReplaceAll(status, "_", " ")),
		Color: 0xF59E0B,
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdWorkload(s *discordgo.Session, i *discordgo.InteractionCreate) {
	b.cmdTeam(s, i)
}

// ── Notifications ───────────────────────────────────────

func (b *Bot) SendChannelMessage(msg string) {
	if b.channelID == "" {
		return
	}
	b.session.ChannelMessageSend(b.channelID, msg)
}

func (b *Bot) SendChannelEmbed(embed *discordgo.MessageEmbed) {
	if b.channelID == "" {
		return
	}
	b.session.ChannelMessageSendEmbed(b.channelID, embed)
}

func (b *Bot) SendDM(userID, msg string) error {
	ch, err := b.session.UserChannelCreate(userID)
	if err != nil {
		return err
	}
	_, err = b.session.ChannelMessageSend(ch.ID, msg)
	return err
}

func (b *Bot) NotifyFollowUp(memberName, discordID, taskTitle string, taskID int64, attempt int, message string) {
	// Send DM if discord ID is available
	if discordID != "" {
		b.SendDM(discordID, fmt.Sprintf("**Task #%d: %s**\n\n%s", taskID, taskTitle, message))
	}

	// Also post to channel
	color := 0xF59E0B // yellow
	if attempt >= 3 {
		color = 0xEF4444 // red
	}

	msgType := "Reminder"
	if attempt >= 2 {
		msgType = "Follow-up"
	}
	if attempt >= 3 {
		msgType = "Escalation"
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("📬 %s → %s", msgType, memberName),
		Description: message,
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Task", Value: fmt.Sprintf("#%d %s", taskID, taskTitle), Inline: true},
			{Name: "Attempt", Value: fmt.Sprintf("%d/3", attempt), Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: "PMAI Coordination"},
	}
	b.SendChannelEmbed(embed)
}

func (b *Bot) NotifyAssignment(memberName, taskTitle string, taskID int64, priority string) {
	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("📌 Task Assigned → %s", memberName),
		Description: fmt.Sprintf("**#%d %s**", taskID, taskTitle),
		Color:       0x06B6D4,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Priority", Value: priority, Inline: true},
		},
	}
	b.SendChannelEmbed(embed)
}

func (b *Bot) NotifyCoordinationReport(report string) {
	// Split long reports into chunks
	chunks := splitMessage(report, 1900)
	for idx, chunk := range chunks {
		if idx == 0 {
			b.SendChannelMessage("**🤖 AI Coordination Report**\n" + chunk)
		} else {
			b.SendChannelMessage(chunk)
		}
	}
}

func (b *Bot) NotifyCheckIn(title string, scheduledAt time.Time, attendees string) {
	embed := &discordgo.MessageEmbed{
		Title: "📅 Check-in Scheduled",
		Color: 0x8B5CF6,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Meeting", Value: title, Inline: true},
			{Name: "When", Value: scheduledAt.Format("Jan 2 at 15:04"), Inline: true},
			{Name: "Attendees", Value: attendees},
		},
	}
	b.SendChannelEmbed(embed)
}

// ── Helpers ─────────────────────────────────────────────

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, msg string) {
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: msg},
	})
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func assigneeOrNone(a string) string {
	if a == "" {
		return "_unassigned_"
	}
	return a
}

func daysUntil(dateStr string) int {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return 0
	}
	return int(time.Until(t).Hours() / 24)
}

func splitMessage(s string, maxLen int) []string {
	if len(s) <= maxLen {
		return []string{s}
	}
	var chunks []string
	for len(s) > 0 {
		end := maxLen
		if end > len(s) {
			end = len(s)
		}
		// Try to split at newline
		if end < len(s) {
			if idx := strings.LastIndex(s[:end], "\n"); idx > 0 {
				end = idx + 1
			}
		}
		chunks = append(chunks, s[:end])
		s = s[end:]
	}
	return chunks
}

// DiscordIDForMember returns the discord_id for a team member
func (b *Bot) DiscordIDForMember(memberID int64) string {
	var discordID string
	// Query from store - we'll need to add this field
	member, err := b.store.GetTeamMember(memberID)
	if err != nil {
		return ""
	}
	_ = member
	// For now return empty - will be populated when users set discord IDs
	return discordID
}

// SetMemberDiscordID is a helper to link a Discord user to a team member
func SetMemberDiscordID(s *store.Store, projectID int64, memberName, discordID string) error {
	member, err := s.GetTeamMemberByName(projectID, memberName)
	if err != nil {
		return fmt.Errorf("member %q not found", memberName)
	}
	_ = member
	_ = discordID
	// Will use store method once discord_id column is added
	return nil
}

// ── Exported for use by other packages ──────────────────

// GetMemberDiscordID retrieves discord ID from the email field (temporary storage)
func (b *Bot) GetMemberDiscordID(memberName string) string {
	m, err := b.store.GetTeamMemberByName(b.projectID, memberName)
	if err != nil {
		return ""
	}
	// Check if email contains a discord ID (digits only = discord ID)
	if len(m.Email) > 15 && isNumeric(m.Email) {
		return m.Email
	}
	return ""
}

func isNumeric(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}
