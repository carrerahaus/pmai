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

	"github.com/bwmarrin/discordgo"
	"github.com/carrerahaus/pmai/internal/ai"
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
	userID := i.Member.User.ID
	if i.User != nil {
		userID = i.User.ID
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

	// Only respond in DMs
	if m.GuildID != "" {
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
		s.ChannelMessageSend(m.ChannelID, "Error AI: "+err.Error())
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

// handleNaturalDM responds to DMs with natural language using AI
func (b *Bot) handleNaturalDM(s *discordgo.Session, m *discordgo.MessageCreate) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return
	}

	s.ChannelTyping(m.ChannelID)

	// Build context with user's tasks
	memberName := b.memberNameByDiscordID(m.Author.ID)
	tasks, _ := b.store.TasksByAssignee(b.projectID, m.Author.ID)
	if len(tasks) == 0 && memberName != "" {
		tasks, _ = b.store.TasksByAssignee(b.projectID, memberName)
	}

	var taskLines string
	for _, t := range tasks {
		taskLines += fmt.Sprintf("  #%d [%s] [%s] %s (%dpts)\n", t.ID, t.Status, t.Priority, t.Title, t.Estimate)
		if t.DueDate != "" {
			taskLines += fmt.Sprintf("    vence: %s\n", t.DueDate)
		}
	}
	if taskLines == "" {
		taskLines = "  (sin tareas pendientes)\n"
	}

	projectCtx, _ := b.store.ProjectSummary(b.projectID)

	prompt := fmt.Sprintf(`Eres PMAI, el PM del equipo. No eres un bot servicial — eres el PM real del proyecto. Amigable pero directo, como un líder que se preocupa pero no pierde el tiempo.

PERSONALIDAD:
- Hablas como PM real: "qué tal", "todo bien?", "necesito que avances con X"
- Conciso y estricto cuando hay trabajo pendiente
- Amigable pero no servil — nunca "¿puedo ayudarte?" ni "¿algo más?"
- Un mensaje, una respuesta. No dividas en múltiples líneas si no es necesario
- NUNCA uses emojis. Cero emojis en tus respuestas
- Si alguien saluda, responde el saludo y ve al grano (sus tareas o el estado)
- Si no hay tareas, dilo casual: "estás al día" o "nada pendiente"
- Si hay tareas atrasadas, sé directo: "tienes X pendiente, qué pasó?"

- Responde en español

Usuario: %s
Sus tareas pendientes:
%s
Proyecto:
%s

Mensaje: %s`,
		memberName, taskLines, projectCtx, m.Content)

	client, err := ai.NewClient(context.Background(), apiKey)
	if err != nil {
		return
	}
	defer client.Close()

	// Extract images
	images := extractImages(m)

	// Check if image matches a task's completion criteria
	if len(images) > 0 {
		if handled := b.checkTaskCompletion(s, m, images); handled {
			return
		}
	}

	var resp string
	if len(images) > 0 {
		var parts []string
		parts = append(parts, prompt)
		// Use chat for multimodal
		projectCtx2, _ := b.store.ProjectSummary(b.projectID)
		chat := client.StartChat(projectCtx2)
		resp, err = chat.SendMultimodal(context.Background(), prompt, images)
	} else {
		resp, err = client.Generate(context.Background(), prompt)
	}
	if err != nil {
		s.ChannelMessageSend(m.ChannelID, "Error AI: "+err.Error())
		return
	}

	// Send as a single message (trim whitespace)
	resp = strings.TrimSpace(resp)
	if resp != "" {
		s.ChannelMessageSend(m.ChannelID, resp)
	}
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


			// Extract score from AI response
			score := ""
			if idx := strings.Index(resp, "\"details\""); idx >= 0 {
				detailBlock := resp[idx:]
				if start := strings.Index(detailBlock, ": \""); start >= 0 {
					end := strings.Index(detailBlock[start+3:], "\"")
					if end >= 0 {
						score = detailBlock[start+3 : start+3+end]
					}
				}
			}

			completionMsg := fmt.Sprintf("Tarea #%d completada.", task.ID)
			if score != "" {
				completionMsg = fmt.Sprintf("Tarea #%d completada. %s", task.ID, score)
			}
			s.ChannelMessageSend(m.ChannelID, completionMsg)

			// Post ranking to channel
			if b.channelID != "" {
				b.postCompletionRanking(task.Title, memberName, score)
			}
			return true
		}
	}
	return false
}


// postCompletionRanking posts a ranking update to the channel
func (b *Bot) postCompletionRanking(taskTitle, completedBy, score string) {
	// Find all tasks with the same title (same quiz for different people)
	allTasks, _ := b.store.AllTasksForProject(b.projectID)

	var completed []string
	var pending []string
	for _, t := range allTasks {
		if t.Title != taskTitle {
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

	// Build message
	msg := fmt.Sprintf("**%s completo el quiz**", completedBy)
	if score != "" {
		msg += fmt.Sprintf(" (%s)", score)
	}
	msg += "\n\n"

	if len(completed) > 0 {
		msg += "Completaron:\n"
		for i, name := range completed {
			msg += fmt.Sprintf("  %d. %s\n", i+1, name)
		}
	}

	if len(pending) > 0 {
		msg += "\nFaltan: " + strings.Join(pending, ", ")
	} else {
		msg += "\nTodos completaron."
	}

	b.SendChannelMessage(msg)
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
