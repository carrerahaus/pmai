package discord

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/carrerahaus/pmai/internal/models"
	"github.com/carrerahaus/pmai/internal/store"
)

type Bot struct {
	session   *discordgo.Session
	store     *store.Store
	projectID int64
	channelID string
	guildID   string
	bossID         string
	allowedMembers map[string]bool
	ready          chan struct{}
}

func NewBot(token string, s *store.Store, projectID int64, channelID, guildID, bossID string, allowedMembers []string) (*Bot, error) {
	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("failed to create discord session: %w", err)
	}

	allowed := make(map[string]bool)
	for _, id := range allowedMembers {
		allowed[id] = true
	}

	bot := &Bot{
		session:        dg,
		store:          s,
		projectID:      projectID,
		channelID:      channelID,
		guildID:        guildID,
		bossID:         bossID,
		allowedMembers: allowed,
		ready:          make(chan struct{}),
	}

	dg.AddHandler(bot.interactionHandler)
	dg.AddHandler(bot.messageHandler)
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
	<-b.ready
	return nil
}

func (b *Bot) Stop() {
	b.session.Close()
}

func (b *Bot) Session() *discordgo.Session {
	return b.session
}

// ── Registro de Slash Commands ──────────────────────────

func (b *Bot) registerCommands() {
	commands := []*discordgo.ApplicationCommand{
		{
			Name:        "estado",
			Description: "Ver el dashboard del proyecto",
		},
		{
			Name:        "tareas",
			Description: "Listar tareas del proyecto",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "estado",
					Description: "Filtrar por estado",
					Required:    false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "backlog", Value: "backlog"},
						{Name: "pendiente", Value: "todo"},
						{Name: "en progreso", Value: "in_progress"},
						{Name: "revisión", Value: "review"},
						{Name: "hecho", Value: "done"},
					},
				},
			},
		},
		{
			Name:        "tablero",
			Description: "Ver el tablero del sprint actual",
		},
		{
			Name:        "equipo",
			Description: "Ver el equipo y carga de trabajo",
		},
		{
			Name:        "crear-tarea",
			Description: "Crear una nueva tarea",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "titulo", Description: "Título de la tarea", Required: true},
				{
					Type: discordgo.ApplicationCommandOptionString, Name: "prioridad", Description: "Prioridad", Required: false,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "baja", Value: "low"},
						{Name: "media", Value: "medium"},
						{Name: "alta", Value: "high"},
						{Name: "crítica", Value: "critical"},
					},
				},
				{Type: discordgo.ApplicationCommandOptionString, Name: "asignado", Description: "Nombre del asignado", Required: false},
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "puntos", Description: "Story points", Required: false},
			},
		},
		{
			Name:        "mover-tarea",
			Description: "Mover una tarea a otro estado",
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "id", Description: "ID de la tarea", Required: true},
				{
					Type: discordgo.ApplicationCommandOptionString, Name: "estado", Description: "Nuevo estado", Required: true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "backlog", Value: "backlog"},
						{Name: "pendiente", Value: "todo"},
						{Name: "en progreso", Value: "in_progress"},
						{Name: "revisión", Value: "review"},
						{Name: "hecho", Value: "done"},
					},
				},
			},
		},
		{
			Name:        "carga",
			Description: "Ver la carga de trabajo del equipo",
		},
		{
			Name:        "organizar",
			Description: "Entrar en modo organizar — planifica con la IA por DM (solo PM)",
		},
		{
			Name:        "salir",
			Description: "Salir del modo organizar",
		},
	}

	appID := b.session.State.User.ID

	// Delete old global commands (cleanup)
	existingGlobal, _ := b.session.ApplicationCommands(appID, "")
	for _, cmd := range existingGlobal {
		b.session.ApplicationCommandDelete(appID, "", cmd.ID)
		log.Printf("deleted old global command: /%s", cmd.Name)
	}

	// Delete old guild commands
	if b.guildID != "" {
		existingGuild, _ := b.session.ApplicationCommands(appID, b.guildID)
		for _, cmd := range existingGuild {
			b.session.ApplicationCommandDelete(appID, b.guildID, cmd.ID)
		}
	}

	// Register globally (works in DMs) AND per guild (instant in server)
	for _, cmd := range commands {
		// Global (for DMs)
		_, err := b.session.ApplicationCommandCreate(appID, "", cmd)
		if err != nil {
			log.Printf("failed to register global /%s: %v", cmd.Name, err)
		}
		// Guild (instant)
		if b.guildID != "" {
			b.session.ApplicationCommandCreate(appID, b.guildID, cmd)
		}
		log.Printf("registered command: /%s", cmd.Name)
	}
}

// ── Handler de Interacciones ────────────────────────────

func (b *Bot) interactionHandler(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	// Get user ID
	userID := ""
	if i.Member != nil && i.Member.User != nil {
		userID = i.Member.User.ID
	} else if i.User != nil {
		userID = i.User.ID
	}

	// Only allow whitelisted members
	if len(b.allowedMembers) > 0 && !b.allowedMembers[userID] {
		return
	}

	// In guild: only respond in the designated channel
	if i.GuildID != "" && b.channelID != "" && i.ChannelID != b.channelID {
		return
	}

	data := i.ApplicationCommandData()

	switch data.Name {
	case "estado":
		b.cmdStatus(s, i)
	case "tareas":
		b.cmdTasks(s, i)
	case "tablero":
		b.cmdBoard(s, i)
	case "equipo", "carga":
		b.cmdTeam(s, i)
	case "crear-tarea":
		b.cmdTaskCreate(s, i)
	case "mover-tarea":
		b.cmdTaskMove(s, i)
	case "organizar":
		b.StartOrganizeMode(s, i, b.bossID)
	case "salir":
		b.StopOrganizeMode(s, i)
	}
}

// ── Comandos ────────────────────────────────────────────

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

	taskSummary := fmt.Sprintf("```\nBacklog:      %d\nPendiente:    %d\nEn progreso:  %d\nRevisión:     %d\nHecho:        %d\n─────────────────\nTotal:        %d (%d%% completado)\n```",
		counts["backlog"], counts["todo"], counts["in_progress"], counts["review"], counts["done"], total, pct)

	fields := []*discordgo.MessageEmbedField{
		{Name: "Tareas", Value: taskSummary, Inline: false},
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
			Name:  fmt.Sprintf("Riesgos abiertos (%d)", len(risks)),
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
				Name:  "Hitos",
				Value: strings.Join(msLines, "\n"),
			})
		}
	}

	embed := &discordgo.MessageEmbed{
		Title:  "📊 " + project.Name + " — Dashboard",
		Color:  0x06B6D4,
		Fields: fields,
		Footer: &discordgo.MessageEmbedFooter{Text: "PMAI · " + time.Now().Format("2 Jan 15:04")},
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdTasks(s *discordgo.Session, i *discordgo.InteractionCreate) {
	status := ""
	for _, opt := range i.ApplicationCommandData().Options {
		if opt.Name == "estado" {
			status = opt.StringValue()
		}
	}

	// In DM: show only the user's tasks
	isDM := i.GuildID == ""
	var tasks []models.Task
	if isDM {
		userID := i.User.ID
		// Query by Discord ID
		tasks, _ = b.store.TasksByAssignee(b.projectID, userID)
		if len(tasks) == 0 {
			if memberName := b.memberNameByDiscordID(userID); memberName != "" {
				tasks, _ = b.store.TasksByAssignee(b.projectID, memberName)
			}
		}
		if status != "" {
			var filtered []models.Task
			for _, t := range tasks {
				if t.Status == status {
					filtered = append(filtered, t)
				}
			}
			tasks = filtered
		}
	} else {
		tasks, _ = b.store.ListTasks(b.projectID, status, "", nil)
	}

	if len(tasks) == 0 {
		respond(s, i, "No hay tareas.")
		return
	}

	statusEmoji := map[string]string{
		"backlog": "⚪", "todo": "🔵", "in_progress": "🟡",
		"review": "🟣", "done": "🟢",
	}
	statusES := map[string]string{
		"backlog": "backlog", "todo": "pendiente", "in_progress": "en progreso",
		"review": "revisión", "done": "hecho",
	}
	priorityES := map[string]string{
		"low": "baja", "medium": "media", "high": "alta", "critical": "crítica",
	}

	var fields []*discordgo.MessageEmbedField
	for _, t := range tasks {
		emoji := statusEmoji[t.Status]
		st := statusES[t.Status]
		pr := priorityES[t.Priority]

		value := ""
		if t.Description != "" {
			value = t.Description + "\n"
		}

		value += fmt.Sprintf("%s %s · %s · %dpts", emoji, st, pr, t.Estimate)
		if !isDM && t.Assignee != "" {
			value += " · " + b.displayAssignee(t.Assignee)
		}
		if t.DueDate != "" {
			days := daysUntil(t.DueDate)
			if days < 0 {
				value += fmt.Sprintf(" · 🚨 venció hace %dd", -days)
			} else if days <= 2 {
				value += fmt.Sprintf(" · ⚠️ vence en %dd", days)
			} else {
				value += fmt.Sprintf(" · vence %s", t.DueDate)
			}
		}
		if b.store.IsBlocked(t.ID) {
			value += " · 🔴 BLOQUEADA"
		}

		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  fmt.Sprintf("#%d %s", t.ID, t.Title),
			Value: value,
		})
	}

	title := "📋 Tareas del proyecto"
	if isDM {
		title = "📋 Mis Tareas"
	}

	embed := &discordgo.MessageEmbed{
		Title:  title,
		Color:  0x06B6D4,
		Fields: fields,
		Footer: &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("%d tareas", len(tasks))},
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

func (b *Bot) cmdBoard(s *discordgo.Session, i *discordgo.InteractionCreate) {
	sprint, _ := b.store.GetActiveSprint(b.projectID)
	if sprint == nil {
		respond(s, i, "No hay sprint activo.")
		return
	}

	tasks, _ := b.store.TasksForSprint(sprint.ID)
	columns := map[string][]string{}
	for _, t := range tasks {
		label := fmt.Sprintf("`#%d` %s", t.ID, trunc(t.Title, 25))
		columns[t.Status] = append(columns[t.Status], label)
	}

	colNames := map[string]string{
		"backlog": "BACKLOG", "todo": "PENDIENTE", "in_progress": "EN PROGRESO",
		"review": "REVISIÓN", "done": "HECHO",
	}

	var fields []*discordgo.MessageEmbedField
	for _, col := range []string{"backlog", "todo", "in_progress", "review", "done"} {
		items := columns[col]
		val := "_vacío_"
		if len(items) > 0 {
			val = strings.Join(items, "\n")
		}
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:   fmt.Sprintf("%s (%d)", colNames[col], len(items)),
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
			load = "🔴 SOBRECARGADO"
		} else if w.LoadScore > 1.0 {
			load = "🟡 ALTA"
		} else if w.OpenTasks == 0 {
			load = "⚪ LIBRE"
		}

		avail := "🟢"
		if !b.store.IsAvailable(w.Member.ID, time.Now()) {
			avail = "🔴"
		}

		lines = append(lines, fmt.Sprintf("%s **%s** · %s · %s\n   %d tareas · %d pts · %dh/sem · %s",
			avail, w.Member.Name, w.Member.Role, w.Member.SkillLevel,
			w.OpenTasks, w.TotalPoints, w.HoursPerWeek, load))
	}

	embed := &discordgo.MessageEmbed{
		Title:       "👥 Equipo",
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
		case "titulo":
			title = opt.StringValue()
		case "prioridad":
			priority = opt.StringValue()
		case "asignado":
			assignee = opt.StringValue()
		case "puntos":
			estimate = int(opt.IntValue())
		}
	}

	// Resolve assignee to Discord ID
	resolvedAssignee := ""
	if assignee != "" {
		resolvedAssignee = b.resolveAssignee(assignee)
	}

	t, err := b.store.CreateTask(b.projectID, title, "", priority, "moderate", estimate, "", resolvedAssignee, nil)
	if err != nil {
		respond(s, i, "Error: "+err.Error())
		return
	}

	assigneeStr := ""
	if resolvedAssignee != "" {
		assigneeStr = b.displayAssignee(resolvedAssignee)
	}
	if assigneeStr == "" {
		assigneeStr = "sin asignar"
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("✅ Tarea #%d creada", t.ID),
		Description: t.Title,
		Color:       0x10B981,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Prioridad", Value: priority, Inline: true},
			{Name: "Puntos", Value: fmt.Sprintf("%d pts", estimate), Inline: true},
			{Name: "Asignado", Value: assigneeStr, Inline: true},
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
		case "estado":
			status = opt.StringValue()
		}
	}

	task, err := b.store.GetTask(taskID)
	if err != nil {
		respond(s, i, fmt.Sprintf("Tarea #%d no encontrada.", taskID))
		return
	}

	oldStatus := task.Status
	if err := b.store.UpdateTaskStatus(taskID, status); err != nil {
		respond(s, i, "Error: "+err.Error())
		return
	}

	statusES := map[string]string{
		"backlog": "backlog", "todo": "pendiente", "in_progress": "en progreso",
		"review": "revisión", "done": "hecho",
	}

	embed := &discordgo.MessageEmbed{
		Title: fmt.Sprintf("📦 Tarea #%d movida", taskID),
		Description: fmt.Sprintf("**%s**\n%s → %s",
			task.Title, statusES[oldStatus], statusES[status]),
		Color: 0xF59E0B,
	}

	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}},
	})
}

// ── Notificaciones ──────────────────────────────────────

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
	if discordID != "" {
		b.SendDM(discordID, fmt.Sprintf("**Tarea #%d: %s**\n\n%s", taskID, taskTitle, message))
	}

	color := 0xF59E0B
	if attempt >= 3 {
		color = 0xEF4444
	}

	msgType := "Recordatorio"
	if attempt >= 2 {
		msgType = "Seguimiento"
	}
	if attempt >= 3 {
		msgType = "Escalación"
	}

	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("📬 %s → %s", msgType, memberName),
		Description: message,
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Tarea", Value: fmt.Sprintf("#%d %s", taskID, taskTitle), Inline: true},
			{Name: "Intento", Value: fmt.Sprintf("%d/3", attempt), Inline: true},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: "PMAI Coordinación"},
	}
	b.SendChannelEmbed(embed)
}

func (b *Bot) NotifyAssignment(memberName, taskTitle string, taskID int64, priority string) {
	embed := &discordgo.MessageEmbed{
		Title:       fmt.Sprintf("📌 Tarea asignada → %s", memberName),
		Description: fmt.Sprintf("**#%d %s**", taskID, taskTitle),
		Color:       0x06B6D4,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Prioridad", Value: priority, Inline: true},
		},
	}
	b.SendChannelEmbed(embed)
}

func (b *Bot) NotifyCoordinationReport(report string) {
	chunks := splitMessage(report, 1900)
	for idx, chunk := range chunks {
		if idx == 0 {
			b.SendChannelMessage("**🤖 Reporte de Coordinación AI**\n" + chunk)
		} else {
			b.SendChannelMessage(chunk)
		}
	}
}

func (b *Bot) NotifyCheckIn(title string, scheduledAt time.Time, attendees string) {
	embed := &discordgo.MessageEmbed{
		Title: "📅 Reunión programada",
		Color: 0x8B5CF6,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Reunión", Value: title, Inline: true},
			{Name: "Cuándo", Value: scheduledAt.Format("2 Jan a las 15:04"), Inline: true},
			{Name: "Asistentes", Value: attendees},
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

func (b *Bot) memberNameByDiscordID(discordID string) string {
	members, _ := b.store.ListTeamMembers(b.projectID)
	for _, m := range members {
		if m.DiscordID == discordID {
			return m.Name
		}
	}
	return ""
}

func (b *Bot) GetMemberDiscordID(memberName string) string {
	m, err := b.store.GetTeamMemberByName(b.projectID, memberName)
	if err != nil {
		return ""
	}
	return m.DiscordID
}

// displayAssignee resolves a Discord ID (or comma-separated IDs) to display names
func (b *Bot) displayAssignee(assignee string) string {
	parts := strings.Split(assignee, ",")
	var names []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		name := b.store.DisplayName(b.projectID, p)
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// resolveAssignee resolves a name/github handle to Discord ID
func (b *Bot) resolveAssignee(identifier string) string {
	return b.store.ResolveDiscordID(b.projectID, identifier)
}
