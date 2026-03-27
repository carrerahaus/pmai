package discord

import (
	"context"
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

	respond(s, i, "🟢 **Modo organizar activado.** Escríbeme por DM lo que necesitas y yo creo las tareas. Usa `/salir` para terminar.")
	s.ChannelMessageSend(dm.ID, "**Modo organizar activo** 🟢\n\nDime qué necesitas hacer y yo propongo tareas, asigno personas y estimo puntos.\n\nEjemplo: _\"necesitamos implementar login OAuth y un dashboard de métricas para el 10 de abril\"_")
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
		respond(s, i, "🔴 **Modo organizar desactivado.**")
	} else {
		respond(s, i, "No estás en modo organizar.")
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

	// Send to AI
	resp, err := session.chat.Send(context.Background(), m.Content)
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
- Máximo 1 emoji por respuesta, solo si es natural
- Si alguien saluda, responde el saludo y ve al grano (sus tareas o el estado)
- Si no hay tareas, dilo casual: "estás al día" o "nada pendiente"
- Si hay tareas atrasadas, sé directo: "tienes X pendiente, qué pasó?"
- NUNCA repitas emojis. NUNCA uses más de 1 emoji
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

	resp, err := client.Generate(context.Background(), prompt)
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
