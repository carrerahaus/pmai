//go:build discord

package discord

import (
	"context"
	"io"
	"net/http"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/carrerahaus/pmai/internal/ai"
	"github.com/carrerahaus/pmai/internal/store"
)

var (
	activeSessions = make(map[string]*organizeSession)
	sessionMu      sync.Mutex
)

type organizeSession struct {
	chat    *ai.ChatSession
	client  *ai.Client
	dmChanID string
}

var (
	dmSessions   = make(map[string]*dmSession)
	dmSessionMu  sync.Mutex
)

type dmSession struct {
	chat     *ai.ChatSession
	client   *ai.Client
	lastUsed time.Time
}

func getDMSession(userID string, st *store.Store, projectID int64) (*dmSession, error) {
	dmSessionMu.Lock()
	defer dmSessionMu.Unlock()

	// Clean expired sessions (15 min idle)
	now := time.Now()
	for id, sess := range dmSessions {
		if now.Sub(sess.lastUsed) > 15*time.Minute {
			sess.client.Close()
			delete(dmSessions, id)
		}
	}

	// Return existing session
	if sess, ok := dmSessions[userID]; ok {
		sess.lastUsed = now
		return sess, nil
	}

	// Create new session
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("no API key")
	}

	client, err := ai.NewClient(context.Background(), apiKey)
	if err != nil {
		return nil, err
	}

	projectCtx, _ := st.ProjectSummary(projectID)

	// Override system prompt for DM chat with commitment support
	chat := client.StartChatWithSystem(projectCtx, `Eres PMAI, el PM del equipo. Directo, conciso, sin emojis. Responde en espanol.

REGLAS:
- Habla como PM real, no como asistente
- Cuando pregunten por tareas pendientes del equipo, SIEMPRE lista quienes faltan con nombre y tarea
- Ejemplo bueno: "Faltan 2 por completar el quiz:\n- Sergio Sutta\n- Angelo Arce"
- Ejemplo malo: "Faltan 2 tareas." (muy escueto, no dice quienes ni que)
- Cuando pregunten "que me falta a mi", responde solo las tareas de quien pregunta
- Por default en canal, responde con vista general del equipo
- Si el usuario dice cuando hara algo ("en 10 min", "manana", "el jueves", "a las 3pm"), responde confirmando y agrega en una linea aparte:
  [COMMIT:taskID:duration]
  Donde duration es en minutos. Ejemplos: "en 10 min" = [COMMIT:11:10], "en 1 hora" = [COMMIT:11:60], "manana" = [COMMIT:11:1440]
- Solo emite COMMIT si hay una tarea pendiente clara y el usuario se comprometio a un tiempo
- Si no hay compromiso de tiempo, NO emitas COMMIT
- Nunca menciones el formato COMMIT al usuario`)

	sess := &dmSession{chat: chat, client: client, lastUsed: now}
	dmSessions[userID] = sess
	return sess, nil
}

// StartOrganizeMode begins a planning session for the boss (DM only)
func (b *Bot) StartOrganizeMode(s *discordgo.Session, i *discordgo.InteractionCreate, bossID string) {
	// Must be in DM
	if i.GuildID != "" {
		respond(s, i, "Este comando solo funciona en mi DM. Escríbeme por privado.")
		return
	}

	userID := ""
	if i.User != nil {
		userID = i.User.ID
	}

	if userID != bossID {
		respond(s, i, "Solo el PM puede usar este comando.")
		return
	}

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		respond(s, i, "GEMINI_API_KEY no configurada.")
		return
	}

	aiClient, err := ai.NewClient(context.Background(), apiKey)
	if err != nil {
		respond(s, i, "Error conectando con AI: "+err.Error())
		return
	}

	projectCtx, _ := b.store.ProjectSummary(b.projectID)
	chat := aiClient.StartChat(projectCtx)

	// Get or create DM channel
	dm, err := s.UserChannelCreate(userID)
	if err != nil {
		respond(s, i, "No pude abrir DM.")
		aiClient.Close()
		return
	}

	sessionMu.Lock()
	// Close existing session if any
	if old, ok := activeSessions[userID]; ok {
		old.client.Close()
	}
	activeSessions[userID] = &organizeSession{
		chat:     chat,
		client:   aiClient,
		dmChanID: dm.ID,
	}
	sessionMu.Unlock()

	respond(s, i, "Modo PM activado. Escríbeme por DM. /salir para terminar.")
	s.ChannelMessageSend(dm.ID, "**Modo PM activo**\nSoy tu PM. Contame los problemas y los distribuimos juntos.\nPreguntame sobre el equipo, carga, skills. Cuando acordemos, creo las tareas.")
}

// StopOrganizeMode ends the planning session
func (b *Bot) StopOrganizeMode(s *discordgo.Session, i *discordgo.InteractionCreate) {
	userID := ""
	if i.User != nil {
		userID = i.User.ID
	} else if i.Member != nil && i.Member.User != nil {
		userID = i.Member.User.ID
	}

	sessionMu.Lock()
	session, ok := activeSessions[userID]
	if ok {
		session.client.Close()
		delete(activeSessions, userID)
	}
	sessionMu.Unlock()

	if ok {
		respond(s, i, "Modo PM desactivado.")
	} else {
		respond(s, i, "No estás en modo PM.")
	}
}

// messageHandler processes DM messages when in organize mode
func (b *Bot) messageHandler(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Ignore bot messages
	if m.Author.Bot {
		return
	}

	// Only allow whitelisted members
	if len(b.allowedMembers) > 0 && !b.allowedMembers[m.Author.ID] {
		return
	}

	// In guild: only respond if bot is mentioned
	if m.GuildID != "" {
		mentioned := false
		for _, u := range m.Mentions {
			if u.ID == s.State.User.ID {
				mentioned = true
				break
			}
		}
		if !mentioned {
			return
		}
		// Handle mention in channel
		b.handleChannelMention(s, m)
		return
	}

	sessionMu.Lock()
	session, ok := activeSessions[m.Author.ID]
	sessionMu.Unlock()

	// No active organize session — handle as natural language DM
	if !ok {
		b.handleNaturalDM(s, m)
		return
	}

	// Only respond in the DM channel
	if m.ChannelID != session.dmChanID {
		return
	}

	// Show typing
	s.ChannelTyping(m.ChannelID)

	// Extract images from attachments
	images := extractImages(m)

	// Send to AI (with images if any)
	var resp string
	var err error
	if len(images) > 0 {
		resp, err = session.chat.SendMultimodal(context.Background(), m.Content, images)
	} else {
		resp, err = session.chat.Send(context.Background(), m.Content)
	}
	if err != nil {
		log.Printf("AI error in organize: %v", err)
		s.ChannelMessageSend(m.ChannelID, "Dame un momento, estoy procesando...")
		return
	}

	// Check for actions and execute them
	actions := ai.ParseActions(resp)
	if len(actions) > 0 {
		var results []string
		for _, action := range actions {
			result := b.executeAction(action)
			if result != "" {
				results = append(results, result)
			}
		}

		// Remove action lines from the display response
		cleanResp := removeActionLines(resp)
		if cleanResp != "" {
			s.ChannelMessageSend(m.ChannelID, cleanResp)
		}
		if len(results) > 0 {
			s.ChannelMessageSend(m.ChannelID, "**Ejecutado:**\n"+strings.Join(results, "\n"))
		}
	} else {
		// Send response as-is (might be a question or clarification)
		chunks := splitMessage(resp, 1900)
		for _, chunk := range chunks {
			s.ChannelMessageSend(m.ChannelID, chunk)
		}
	}
}

func (b *Bot) executeAction(action ai.Action) string {
	switch action.Type {
	case "create_task":
		title := action.Params["title"]
		priority := action.Params["priority"]
		if priority == "" {
			priority = "medium"
		}
		complexity := action.Params["complexity"]
		if complexity == "" {
			complexity = "moderate"
		}
		assigneeRaw := action.Params["assignee"]
		estimate, _ := strconv.Atoi(action.Params["estimate"])
		due := action.Params["due"]

		// Resolve assignee names to Discord IDs
		var resolvedParts []string
		var displayParts []string
		if assigneeRaw != "" {
			for _, a := range strings.Split(assigneeRaw, ",") {
				a = strings.TrimSpace(a)
				if a == "" {
					continue
				}
				resolved := b.resolveAssignee(a)
				resolvedParts = append(resolvedParts, resolved)
				displayParts = append(displayParts, b.store.DisplayName(b.projectID, resolved))
			}
		}
		assignee := strings.Join(resolvedParts, ", ")
		displayAssignee := strings.Join(displayParts, ", ")

		t, err := b.store.CreateTask(b.projectID, title, "", priority, complexity, estimate, "", assignee, nil, due)
		if err != nil {
			log.Printf("create_task error: %v", err)
			return fmt.Sprintf("❌ Error creando \"%s\": %v", title, err)
		}

		result := fmt.Sprintf("✅ #%d **%s** [%s, %dpts] → %s", t.ID, t.Title, priority, estimate, displayAssignee)
		if due != "" {
			result += fmt.Sprintf(" (vence %s)", due)
		}

		// Notify each assignee via DM
		for _, discordID := range resolvedParts {
			b.SendDM(discordID, fmt.Sprintf("📌 **Nueva tarea asignada: #%d %s**\nPrioridad: %s | Puntos: %d", t.ID, t.Title, priority, estimate))
		}

		return result

	case "move_task":
		id, _ := strconv.ParseInt(action.Params["id"], 10, 64)
		status := action.Params["status"]
		// Normalize status — AI sometimes says "completed" instead of "done"
		statusMap := map[string]string{
			"completed": "done", "complete": "done", "completado": "done", "completada": "done",
			"hecho": "done", "hecha": "done", "terminado": "done", "terminada": "done",
			"pendiente": "todo", "en_progreso": "in_progress", "en progreso": "in_progress",
			"revisión": "review", "revision": "review",
		}
		if mapped, ok := statusMap[status]; ok {
			status = mapped
		}
		if err := b.store.UpdateTaskStatus(id, status); err != nil {
			return fmt.Sprintf("❌ Error moviendo #%d: %v", id, err)
		}
		return fmt.Sprintf("✅ #%d → %s", id, status)

	case "assign_task":
		id, _ := strconv.ParseInt(action.Params["id"], 10, 64)
		assigneeRaw := action.Params["assignee"]
		resolved := b.resolveAssignee(assigneeRaw)
		if err := b.store.AssignTask(id, resolved); err != nil {
			return fmt.Sprintf("❌ Error asignando #%d: %v", id, err)
		}
		return fmt.Sprintf("✅ #%d → @%s", id, b.store.DisplayName(b.projectID, resolved))

	case "add_risk":
		title := action.Params["title"]
		impact := action.Params["impact"]
		likelihood := action.Params["likelihood"]
		r, err := b.store.AddRisk(b.projectID, title, impact, likelihood, "", "")
		if err != nil {
			return fmt.Sprintf("❌ Error: %v", err)
		}
		return fmt.Sprintf("✅ Riesgo #%d: %s", r.ID, title)

	case "add_decision":
		title := action.Params["title"]
		decision := action.Params["decision"]
		by := action.Params["by"]
		d, err := b.store.AddDecision(b.projectID, title, "", decision, by)
		if err != nil {
			return fmt.Sprintf("❌ Error: %v", err)
		}
		return fmt.Sprintf("✅ Decisión #%d: %s", d.ID, title)

	default:
		return ""
	}
}

// handleChannelMention responds when someone @mentions the bot in a channel
func (b *Bot) handleChannelMention(s *discordgo.Session, m *discordgo.MessageCreate) {
	s.ChannelTyping(m.ChannelID)

	// Get or create session for this user (reuses DM session logic)
	sess, err := getDMSession(m.Author.ID, b.store, b.projectID)
	if err != nil {
		return
	}

	memberName := b.memberNameByDiscordID(m.Author.ID)
	if memberName == "" {
		memberName = m.Author.Username
	}

	// Build context with ALL project tasks (channel = team view)
	allTasks, _ := b.store.AllTasksForProject(b.projectID)
	var taskLines string
	for _, t := range allTasks {
		assigneeName := b.store.DisplayName(b.projectID, t.Assignee)
		if assigneeName == t.Assignee {
			assigneeName = "sin asignar"
		}
		taskLines += fmt.Sprintf("  #%d [%s] [%s] %s -> %s", t.ID, t.Status, t.Priority, t.Title, assigneeName)
		if t.DueDate != "" {
			taskLines += fmt.Sprintf(" (vence %s)", t.DueDate)
		}
		taskLines += "\n"
	}

	// Strip the bot mention from the message
	cleanMsg := m.Content
	for _, u := range m.Mentions {
		cleanMsg = strings.ReplaceAll(cleanMsg, "<@"+u.ID+">", "")
		cleanMsg = strings.ReplaceAll(cleanMsg, "<@!"+u.ID+">", "")
	}
	cleanMsg = strings.TrimSpace(cleanMsg)
	if cleanMsg == "" {
		cleanMsg = "hola"
	}

	msg := fmt.Sprintf("[Usuario: %s pregunta en el canal del equipo | Todas las tareas del proyecto:\n%s]\n%s", memberName, taskLines, cleanMsg)

	images := extractImages(m)
	var resp string
	if len(images) > 0 {
		resp, err = sess.chat.SendMultimodal(context.Background(), msg, images)
	} else {
		resp, err = sess.chat.Send(context.Background(), msg)
	}
	if err != nil {
		return
	}

	resp = strings.TrimSpace(resp)
	if resp != "" {
		// Build embed with project context
		allTasks, _ := b.store.AllTasksForProject(b.projectID)
		done := 0
		total := 0
		for _, t := range allTasks {
			if t.Status != "done" || t.CompletionCriteria != "" {
				total++
				if t.Status == "done" {
					done++
				}
			}
		}

		// Progress bar
		pct := 0
		if total > 0 {
			pct = (done * 100) / total
		}
		barLen := 16
		filled := (barLen * pct) / 100
		bar := strings.Repeat("\u2588", filled) + strings.Repeat("\u2591", barLen-filled)

		// Color based on progress
		color := 0xF59E0B // yellow
		if pct >= 80 {
			color = 0x10B981 // green
		} else if pct < 30 {
			color = 0xEF4444 // red
		}

		embed := &discordgo.MessageEmbed{
			Description: resp,
			Color:       color,
			Footer: &discordgo.MessageEmbedFooter{
				Text: fmt.Sprintf("%s %d%% | %d/%d tareas", bar, pct, done, total),
			},
		}

		s.ChannelMessageSendEmbed(m.ChannelID, embed)
	}
}

// handleNaturalDM responds to DMs with natural language using AI (with session history)
func (b *Bot) handleNaturalDM(s *discordgo.Session, m *discordgo.MessageCreate) {
	s.ChannelTyping(m.ChannelID)

	// Check if image matches a task's completion criteria
	images := extractImages(m)
	if len(images) > 0 {
		if handled := b.checkTaskCompletion(s, m, images); handled {
			return
		}
	}

	// Get or create DM session (15 min expiry, ~30 msg history via Gemini)
	sess, err := getDMSession(m.Author.ID, b.store, b.projectID)
	if err != nil {
		return
	}

	// Build user context for first message feel
	memberName := b.memberNameByDiscordID(m.Author.ID)
	tasks, _ := b.store.TasksByAssignee(b.projectID, m.Author.ID)
	if len(tasks) == 0 && memberName != "" {
		tasks, _ = b.store.TasksByAssignee(b.projectID, memberName)
	}

	var taskLines string
	for _, t := range tasks {
		taskLines += fmt.Sprintf("  #%d [%s] [%s] %s", t.ID, t.Status, t.Priority, t.Title)
		if t.DueDate != "" {
			taskLines += fmt.Sprintf(" (vence %s)", t.DueDate)
		}
		taskLines += "\n"
	}
	if taskLines == "" {
		taskLines = "(sin tareas pendientes)"
	}

	msg := fmt.Sprintf("[Usuario: %s | Tareas: %s]\n%s", memberName, taskLines, m.Content)

	var resp string
	if len(images) > 0 {
		resp, err = sess.chat.SendMultimodal(context.Background(), msg, images)
	} else {
		resp, err = sess.chat.Send(context.Background(), msg)
	}
	if err != nil {
		log.Printf("AI error in DM: %v", err)
		// Silently ignore - user just sees no response or delayed response
		return
	}

	resp = strings.TrimSpace(resp)

	// Parse and handle commitments
	resp = b.parseCommitments(resp, m.Author.ID)

	if resp != "" {
		s.ChannelMessageSend(m.ChannelID, resp)
	}
}

// parseCommitments extracts [COMMIT:taskID:minutes] from AI response and saves them
func (b *Bot) parseCommitments(text string, discordID string) string {
	var cleanLines []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[COMMIT:") {
			// Parse [COMMIT:taskID:minutes]
			inner := strings.TrimPrefix(trimmed, "[COMMIT:")
			inner = strings.TrimSuffix(inner, "]")
			parts := strings.Split(inner, ":")
			if len(parts) == 2 {
				taskID, err1 := strconv.ParseInt(parts[0], 10, 64)
				minutes, err2 := strconv.Atoi(parts[1])
				if err1 == nil && err2 == nil {
					dueAt := time.Now().Add(time.Duration(minutes) * time.Minute)
					b.store.SaveCommitment(b.projectID, taskID, discordID, dueAt)
					log.Printf("Commitment saved: task #%d, due in %dm", taskID, minutes)
				}
			}
		} else {
			cleanLines = append(cleanLines, line)
		}
	}
	return strings.TrimSpace(strings.Join(cleanLines, "\n"))
}

// checkTaskCompletion checks if an image completes a task with criteria
func (b *Bot) checkTaskCompletion(s *discordgo.Session, m *discordgo.MessageCreate, images []ai.ImageData) bool {
	tasksWithCriteria, _ := b.store.TasksWithCriteria(b.projectID, m.Author.ID)
	if len(tasksWithCriteria) == 0 {
		return false
	}

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return false
	}

	client, err := ai.NewClient(context.Background(), apiKey)
	if err != nil {
		return false
	}
	defer client.Close()

	for _, task := range tasksWithCriteria {
		prompt := fmt.Sprintf(`Analiza esta imagen. La tarea es: "%s"
Criterio de completacion: "%s"

Responde SOLO con un JSON (sin markdown):
{"completed": true/false, "details": "info extraida de la imagen (nombre, puntaje, etc)"}

Si la imagen muestra evidencia de que el criterio se cumple, completed=true.`, task.Title, task.CompletionCriteria)

		projectCtx, _ := b.store.ProjectSummary(b.projectID)
		chat := client.StartChat(projectCtx)
		resp, err := chat.SendMultimodal(context.Background(), prompt, images)
		if err != nil {
			continue
		}

		// Parse response - look for "completed": true
		if strings.Contains(resp, `"completed": true`) || strings.Contains(resp, `"completed":true`) {
			// Mark task as done
			b.store.UpdateTaskStatus(task.ID, "done")
			memberName := b.store.DisplayName(b.projectID, m.Author.ID)


			// Use AI response as details
			details := strings.TrimSpace(resp)
			// Remove JSON wrapper if present
			details = strings.ReplaceAll(details, "```json", "")
			details = strings.ReplaceAll(details, "```", "")
			details = strings.TrimSpace(details)

			s.ChannelMessageSend(m.ChannelID, fmt.Sprintf("Tarea #%d completada. %s", task.ID, details))

			// Post ranking to channel
			if b.channelID != "" {
				b.postCompletionRanking(task.Title, memberName, details)
			}
			return true
		}
	}
	return false
}


// postCompletionRanking posts a ranking update to the channel
func (b *Bot) postCompletionRanking(taskTitle, completedBy, score string) {
	// Find all tasks with the same completion criteria (same type of task for different people)
	allTasks, _ := b.store.AllTasksForProject(b.projectID)

	// Find the criteria of the completed task
	var matchCriteria string
	for _, t := range allTasks {
		if t.Title == taskTitle && t.CompletionCriteria != "" {
			matchCriteria = t.CompletionCriteria
			break
		}
	}
	if matchCriteria == "" {
		// Fallback: just post simple completion message
		b.SendChannelMessage(fmt.Sprintf("**%s completo una tarea**", completedBy))
		return
	}

	var completed []string
	var pending []string
	for _, t := range allTasks {
		if t.CompletionCriteria != matchCriteria {
			continue
		}
		name := b.store.DisplayName(b.projectID, t.Assignee)
		if name == t.Assignee && t.Assignee != "" {
			// Could not resolve, try comma-separated
			parts := strings.Split(t.Assignee, ", ")
			for _, p := range parts {
				n := b.store.DisplayName(b.projectID, strings.TrimSpace(p))
				if t.Status == "done" {
					completed = append(completed, n)
				} else {
					pending = append(pending, n)
				}
			}
			continue
		}
		if t.Status == "done" {
			completed = append(completed, name)
		} else {
			pending = append(pending, name)
		}
	}

	// Build embed
	total := len(completed) + len(pending)
	pct := 0
	if total > 0 {
		pct = (len(completed) * 100) / total
	}
	barLen := 16
	filled := (barLen * pct) / 100
	bar := strings.Repeat("\u2588", filled) + strings.Repeat("\u2591", barLen-filled)

	// Ranking list
	desc := ""
	medals := []string{"\U0001f947", "\U0001f948", "\U0001f949"}
	for i, name := range completed {
		medal := fmt.Sprintf("%d.", i+1)
		if i < 3 {
			medal = medals[i]
		}
		desc += fmt.Sprintf("%s %s\n", medal, name)
	}
	for _, name := range pending {
		desc += fmt.Sprintf("\u2b1c %s\n", name)
	}

	// Color
	color := 0xF59E0B // yellow
	if pct >= 100 {
		color = 0x10B981 // green
	} else if pct < 30 {
		color = 0xEF4444 // red
	}

	title := fmt.Sprintf("%s completo la tarea", completedBy)

	footer := fmt.Sprintf("%s %d%% | %d/%d completaron", bar, pct, len(completed), total)
	if len(pending) == 0 {
		footer = fmt.Sprintf("%s 100%% | Todos completaron", strings.Repeat("\u2588", barLen))
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: desc,
		Color:       color,
		Footer:      &discordgo.MessageEmbedFooter{Text: footer},
	}

	b.SendChannelEmbed(embed)
}

// extractImages downloads image attachments from a Discord message
func extractImages(m *discordgo.MessageCreate) []ai.ImageData {
	var images []ai.ImageData
	for _, a := range m.Attachments {
		if a.Width == 0 { // not an image
			continue
		}
		resp, err := http.Get(a.URL)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}
		mime := a.ContentType
		if mime == "" {
			mime = "image/png"
		}
		images = append(images, ai.ImageData{MimeType: mime, Data: data})
	}
	return images
}

func removeActionLines(text string) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "[ACTION:") {
			lines = append(lines, line)
		}
	}
	result := strings.TrimSpace(strings.Join(lines, "\n"))
	return result
}
