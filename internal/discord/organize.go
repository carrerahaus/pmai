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

	sessionMu.Lock()
	session, ok := activeSessions[m.Author.ID]
	sessionMu.Unlock()

	if !ok {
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
		assignee := action.Params["assignee"]
		estimate, _ := strconv.Atoi(action.Params["estimate"])
		due := action.Params["due"]

		t, err := b.store.CreateTask(b.projectID, title, "", priority, complexity, estimate, "", assignee, nil, due)
		if err != nil {
			log.Printf("create_task error: %v", err)
			return fmt.Sprintf("❌ Error creando \"%s\": %v", title, err)
		}

		result := fmt.Sprintf("✅ #%d **%s** [%s, %dpts] → %s", t.ID, t.Title, priority, estimate, assignee)
		if due != "" {
			result += fmt.Sprintf(" (vence %s)", due)
		}

		// Notify assignee
		if assignee != "" {
			discordID := b.GetMemberDiscordID(assignee)
			if discordID != "" {
				b.SendDM(discordID, fmt.Sprintf("📌 **Nueva tarea asignada: #%d %s**\nPrioridad: %s | Puntos: %d", t.ID, t.Title, priority, estimate))
			}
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
		assignee := action.Params["assignee"]
		if err := b.store.AssignTask(id, assignee); err != nil {
			return fmt.Sprintf("❌ Error asignando #%d: %v", id, err)
		}
		return fmt.Sprintf("✅ #%d → @%s", id, assignee)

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
