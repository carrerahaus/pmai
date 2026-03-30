package discord

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/carrerahaus/pmai/internal/store"
)

// ── Standup Diario ──────────────────────────────────────

func (b *Bot) SendDailyStandup(memberName, discordID string, tasks []string) {
	if discordID == "" {
		return
	}

	taskList := "No tienes tareas asignadas."
	if len(tasks) > 0 {
		taskList = strings.Join(tasks, "\n")
	}

	msg := fmt.Sprintf("**Buenos días %s** 👋\n\nTus tareas pendientes:\n%s\n\n¿En qué vas a trabajar hoy? ¿Tienes algún bloqueador?",
		firstName(memberName), taskList)

	b.SendDM(discordID, msg)
}

// ── Recordatorios de Deadline ───────────────────────────

func (b *Bot) SendDeadlineReminder(memberName, discordID, taskTitle string, taskID int64, dueDate string, daysLeft int) {
	urgency := "📅"
	extra := ""
	if daysLeft <= 0 {
		urgency = "🚨"
		extra = " **VENCIDA**"
	} else if daysLeft == 1 {
		urgency = "⚠️"
		extra = " — **mañana**"
	}

	msg := fmt.Sprintf("%s **Tarea #%d: %s**\nFecha límite: %s%s\n%s, necesito que priorices esto.",
		urgency, taskID, taskTitle, dueDate, extra, firstName(memberName))

	if discordID != "" {
		b.SendDM(discordID, msg)
	}

	// Also post to channel if overdue
	if daysLeft <= 0 {
		embed := &discordgo.MessageEmbed{
			Title:       fmt.Sprintf("🚨 VENCIDA: Tarea #%d", taskID),
			Description: fmt.Sprintf("**%s** — asignada a %s\nFecha límite: %s (hace %d dia(s))", taskTitle, memberName, dueDate, -daysLeft),
			Color:       0xEF4444,
		}
		b.SendChannelEmbed(embed)
	}
}

// ── Reporte Diario al Jefe ──────────────────────────────

func (b *Bot) SendBossReport(bossDiscordID string, projectName string, workloads []store.MemberWorkload, overdue []TaskInfoExported, dueSoon []TaskInfoExported, performances []store.MemberPerformance) {
	if bossDiscordID == "" {
		return
	}

	// Team status
	var teamLines []string
	for _, w := range workloads {
		status := "🟢"
		if w.OpenTasks == 0 {
			status = "⚪"
		} else if w.LoadScore > 1.5 {
			status = "🔴"
		}
		teamLines = append(teamLines, fmt.Sprintf("%s %s: %d tareas, %d pts",
			status, w.Member.Name, w.OpenTasks, w.TotalPoints))
	}

	// Overdue
	var overdueLines []string
	for _, t := range overdue {
		overdueLines = append(overdueLines, fmt.Sprintf("🚨 #%d %s (@%s) — venció %s", t.ID, t.Title, t.Assignee, t.DueDate))
	}

	// Due soon
	var soonLines []string
	for _, t := range dueSoon {
		soonLines = append(soonLines, fmt.Sprintf("⚠️ #%d %s (@%s) — vence %s", t.ID, t.Title, t.Assignee, t.DueDate))
	}

	// Performance
	var perfLines []string
	for _, p := range performances {
		emoji := "🟢"
		if p.Score < 50 {
			emoji = "🔴"
		} else if p.Score < 75 {
			emoji = "🟡"
		}
		perfLines = append(perfLines, fmt.Sprintf("%s %s: %.0f/100 (%d hechas, %d a tiempo, %d tarde, %d follow-ups)",
			emoji, p.Member.Name, p.Score, p.TasksDone, p.TasksOnTime, p.TasksLate, p.FollowupsTotal))
	}

	msg := fmt.Sprintf("**📊 Reporte diario — %s**\n__%s__\n\n", projectName, time.Now().Format("2 Jan 2006"))

	msg += "**Equipo:**\n" + strings.Join(teamLines, "\n") + "\n\n"

	if len(overdueLines) > 0 {
		msg += "**Tareas vencidas:**\n" + strings.Join(overdueLines, "\n") + "\n\n"
	}

	if len(soonLines) > 0 {
		msg += "**Próximas a vencer:**\n" + strings.Join(soonLines, "\n") + "\n\n"
	}

	if len(perfLines) > 0 {
		msg += "**Rendimiento:**\n" + strings.Join(perfLines, "\n")
	}

	b.SendDM(bossDiscordID, msg)
}

// ── Escalación al Jefe ──────────────────────────────────

func (b *Bot) EscalateToBoss(bossDiscordID, memberName, taskTitle string, taskID int64, reason string) {
	if bossDiscordID == "" {
		return
	}

	msg := fmt.Sprintf("**🔴 Escalación — Tarea #%d**\n**%s** asignada a %s\n\nMotivo: %s\n\n¿Qué quieres hacer? Reasignar, extender deadline, o hablar con la persona.",
		taskID, taskTitle, memberName, reason)

	b.SendDM(bossDiscordID, msg)
}

// ── Evaluación Semanal ──────────────────────────────────

func (b *Bot) SendWeeklyEval(bossDiscordID string, performances []store.MemberPerformance) {
	if bossDiscordID == "" {
		return
	}

	msg := "**📋 Evaluación semanal del equipo**\n\n"

	for _, p := range performances {
		grade := "A"
		if p.Score < 50 {
			grade = "D"
		} else if p.Score < 65 {
			grade = "C"
		} else if p.Score < 80 {
			grade = "B"
		}

		msg += fmt.Sprintf("**%s** — %s (%.0f/100)\n", p.Member.Name, grade, p.Score)
		msg += fmt.Sprintf("  Completadas: %d | A tiempo: %d | Tarde: %d\n", p.TasksDone, p.TasksOnTime, p.TasksLate)
		msg += fmt.Sprintf("  Follow-ups necesarios: %d | Promedio cierre: %.1f días\n\n", p.FollowupsTotal, p.AvgDaysToClose)
	}

	b.SendDM(bossDiscordID, msg)
}

// ── Helpers ─────────────────────────────────────────────

type TaskInfoExported struct {
	ID       int64
	Title    string
	Assignee string
	DueDate  string
}

func firstName(name string) string {
	parts := strings.Fields(name)
	if len(parts) > 0 {
		return parts[0]
	}
	return name
}
