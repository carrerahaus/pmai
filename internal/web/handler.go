package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/carrerahaus/pmai/internal/config"
	"github.com/carrerahaus/pmai/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

type Handler struct {
	store *store.Store
	cfg   *config.Config
	funcs template.FuncMap
}

func NewHandler(s *store.Store, c *config.Config) *Handler {
	h := &Handler{store: s, cfg: c}
	h.funcs = template.FuncMap{
		"statusColor": func(s string) string {
			switch s {
			case "done":
				return "emerald"
			case "in_progress":
				return "amber"
			case "review":
				return "violet"
			case "todo":
				return "cyan"
			default:
				return "slate"
			}
		},
		"priorityColor": func(p string) string {
			switch p {
			case "critical":
				return "red"
			case "high":
				return "orange"
			case "medium":
				return "slate"
			case "low":
				return "gray"
			default:
				return "slate"
			}
		},
		"skillColor": func(s string) string {
			switch s {
			case "lead":
				return "amber"
			case "senior":
				return "emerald"
			case "mid":
				return "cyan"
			case "junior":
				return "slate"
			default:
				return "slate"
			}
		},
		"pct": func(a, b int) int {
			if b == 0 {
				return 0
			}
			return (a * 100) / b
		},
		"fmtDate": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format("Jan 2, 15:04")
		},
		"shortDate": func(s string) string {
			if t, err := time.Parse("2006-01-02", s); err == nil {
				return t.Format("Jan 2")
			}
			return s
		},
		"daysUntil": func(s string) int {
			if t, err := time.Parse("2006-01-02", s); err == nil {
				return int(time.Until(t).Hours() / 24)
			}
			return 0
		},
		"truncate": func(s string, n int) string {
			if len(s) <= n {
				return s
			}
			return s[:n-3] + "..."
		},
		"derefInt64": func(p *int64) int64 {
			if p == nil {
				return 0
			}
			return *p
		},
		"upper": strings.ToUpper,
		"list": func(items ...string) []string { return items },
		"int": func(f float64) int { return int(f) },
		"mul": func(a, b float64) float64 { return a * b },
		"replace": func(s, old, new string) string {
			return strings.ReplaceAll(s, old, new)
		},
	}
	return h
}

func (h *Handler) parseTemplate(pages ...string) *template.Template {
	files := []string{"templates/layout.html"}
	for _, p := range pages {
		files = append(files, "templates/"+p+".html")
	}
	return template.Must(template.New("").Funcs(h.funcs).ParseFS(templateFS, files...))
}

func (h *Handler) getProjectID() (int64, error) {
	if h.cfg.ActiveProject == "" {
		return 0, fmt.Errorf("no active project")
	}
	p, err := h.store.GetProjectByName(h.cfg.ActiveProject)
	if err != nil {
		return 0, err
	}
	return p.ID, nil
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", h.dashboard)
	mux.HandleFunc("GET /tasks", h.tasks)
	mux.HandleFunc("GET /team", h.team)
	mux.HandleFunc("GET /sprint", h.sprint)
	mux.HandleFunc("GET /risks", h.risks)
	mux.HandleFunc("GET /decisions", h.decisions)
	mux.HandleFunc("GET /milestones", h.milestones)

	// API endpoints for HTMX
	mux.HandleFunc("POST /api/tasks/{id}/move", h.apiMoveTask)
	mux.HandleFunc("POST /api/tasks", h.apiCreateTask)
	mux.HandleFunc("POST /api/coordinate", h.apiCoordinate)

	return mux
}

// ── Pages ────────────────────────────────────────────────

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	pid, err := h.getProjectID()
	if err != nil {
		http.Error(w, "No active project. Run: pmai project switch <name>", 500)
		return
	}

	project, _ := h.store.GetProject(pid)
	counts, _ := h.store.CountTasksByStatus(pid)
	members, _ := h.store.ListTeamMembers(pid)
	workloads, _ := h.store.TeamWorkload(pid)
	milestones, _ := h.store.ListMilestones(pid)
	risksOpen, _ := h.store.ListRisks(pid, "open")
	sprint, _ := h.store.GetActiveSprint(pid)
	recent, _ := h.store.RecentTasks(pid, time.Now().Add(-48*time.Hour))
	upcoming, _ := h.store.UpcomingCheckIn(pid)

	total := 0
	for _, c := range counts {
		total += c
	}

	var sprintData map[string]any
	if sprint != nil {
		donePts, totalPts := h.store.SprintVelocity(sprint.ID)
		tasks, _ := h.store.TasksForSprint(sprint.ID)
		sprintDone := 0
		for _, t := range tasks {
			if t.Status == "done" {
				sprintDone++
			}
		}
		sprintData = map[string]any{
			"Sprint":    sprint,
			"DonePts":   donePts,
			"TotalPts":  totalPts,
			"DoneTasks": sprintDone,
			"TotalTasks": len(tasks),
		}
	}

	data := map[string]any{
		"Page":       "dashboard",
		"Project":    project,
		"Counts":     counts,
		"Total":      total,
		"Members":    members,
		"Workloads":  workloads,
		"Milestones": milestones,
		"Risks":      risksOpen,
		"SprintData": sprintData,
		"Recent":     recent,
		"CheckIn":    upcoming,
	}

	h.parseTemplate("dashboard").ExecuteTemplate(w, "layout", data)
}

func (h *Handler) tasks(w http.ResponseWriter, r *http.Request) {
	pid, err := h.getProjectID()
	if err != nil {
		http.Error(w, "No active project", 500)
		return
	}

	project, _ := h.store.GetProject(pid)
	tasks, _ := h.store.AllTasksForProject(pid)
	members, _ := h.store.ListTeamMembers(pid)

	columns := map[string][]map[string]any{}
	for _, status := range []string{"backlog", "todo", "in_progress", "review", "done"} {
		columns[status] = []map[string]any{}
	}
	for _, t := range tasks {
		blocked := h.store.IsBlocked(t.ID)
		columns[t.Status] = append(columns[t.Status], map[string]any{
			"Task":    t,
			"Blocked": blocked,
		})
	}

	data := map[string]any{
		"Page":    "tasks",
		"Project": project,
		"Columns": columns,
		"Members": members,
		"Statuses": []string{"backlog", "todo", "in_progress", "review", "done"},
	}

	h.parseTemplate("tasks").ExecuteTemplate(w, "layout", data)
}

func (h *Handler) team(w http.ResponseWriter, r *http.Request) {
	pid, err := h.getProjectID()
	if err != nil {
		http.Error(w, "No active project", 500)
		return
	}

	project, _ := h.store.GetProject(pid)
	workloads, _ := h.store.TeamWorkload(pid)

	type memberInfo struct {
		Workload  store.MemberWorkload
		Schedule  *store.MemberScheduleInfo
		Available bool
	}

	var members []memberInfo
	for _, w := range workloads {
		sched, _ := h.store.GetSchedule(w.Member.ID)
		var schedInfo *store.MemberScheduleInfo
		if sched != nil {
			schedInfo = &store.MemberScheduleInfo{
				Timezone:  sched.Timezone,
				WorkStart: sched.WorkStart,
				WorkEnd:   sched.WorkEnd,
				WorkDays:  sched.WorkDays,
				Hours:     sched.HoursPerWeek,
			}
		}
		members = append(members, memberInfo{
			Workload:  w,
			Schedule:  schedInfo,
			Available: h.store.IsAvailable(w.Member.ID, time.Now()),
		})
	}

	data := map[string]any{
		"Page":    "team",
		"Project": project,
		"Members": members,
	}

	h.parseTemplate("team").ExecuteTemplate(w, "layout", data)
}

func (h *Handler) sprint(w http.ResponseWriter, r *http.Request) {
	pid, err := h.getProjectID()
	if err != nil {
		http.Error(w, "No active project", 500)
		return
	}

	project, _ := h.store.GetProject(pid)
	sp, _ := h.store.GetActiveSprint(pid)
	if sp == nil {
		http.Error(w, "No active sprint", 404)
		return
	}

	tasks, _ := h.store.TasksForSprint(sp.ID)
	columns := map[string][]map[string]any{}
	for _, status := range []string{"backlog", "todo", "in_progress", "review", "done"} {
		columns[status] = []map[string]any{}
	}
	for _, t := range tasks {
		blocked := h.store.IsBlocked(t.ID)
		columns[t.Status] = append(columns[t.Status], map[string]any{
			"Task":    t,
			"Blocked": blocked,
		})
	}

	donePts, totalPts := h.store.SprintVelocity(sp.ID)

	data := map[string]any{
		"Page":     "sprint",
		"Project":  project,
		"Sprint":   sp,
		"Columns":  columns,
		"Statuses": []string{"backlog", "todo", "in_progress", "review", "done"},
		"DonePts":  donePts,
		"TotalPts": totalPts,
	}

	h.parseTemplate("sprint").ExecuteTemplate(w, "layout", data)
}

func (h *Handler) risks(w http.ResponseWriter, r *http.Request) {
	pid, _ := h.getProjectID()
	project, _ := h.store.GetProject(pid)
	allRisks, _ := h.store.ListRisks(pid, "")

	data := map[string]any{
		"Page":    "risks",
		"Project": project,
		"Risks":   allRisks,
	}

	h.parseTemplate("generic").ExecuteTemplate(w, "layout", data)
}

func (h *Handler) decisions(w http.ResponseWriter, r *http.Request) {
	pid, _ := h.getProjectID()
	project, _ := h.store.GetProject(pid)
	decs, _ := h.store.ListDecisions(pid)

	data := map[string]any{
		"Page":      "decisions",
		"Project":   project,
		"Decisions": decs,
	}

	h.parseTemplate("generic").ExecuteTemplate(w, "layout", data)
}

func (h *Handler) milestones(w http.ResponseWriter, r *http.Request) {
	pid, _ := h.getProjectID()
	project, _ := h.store.GetProject(pid)
	ms, _ := h.store.ListMilestones(pid)

	data := map[string]any{
		"Page":       "milestones",
		"Project":    project,
		"Milestones": ms,
	}

	h.parseTemplate("generic").ExecuteTemplate(w, "layout", data)
}

// ── API endpoints ────────────────────────────────────────

func (h *Handler) apiMoveTask(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, _ := strconv.ParseInt(idStr, 10, 64)
	status := r.FormValue("status")

	valid := map[string]bool{"backlog": true, "todo": true, "in_progress": true, "review": true, "done": true}
	if !valid[status] {
		http.Error(w, "invalid status", 400)
		return
	}

	if err := h.store.UpdateTaskStatus(id, status); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	// Return updated task card for HTMX swap
	w.Header().Set("HX-Redirect", r.Header.Get("HX-Current-URL"))
	w.WriteHeader(200)
}

func (h *Handler) apiCreateTask(w http.ResponseWriter, r *http.Request) {
	pid, err := h.getProjectID()
	if err != nil {
		http.Error(w, "no project", 500)
		return
	}

	title := r.FormValue("title")
	priority := r.FormValue("priority")
	complexity := r.FormValue("complexity")
	assignee := r.FormValue("assignee")
	estimate, _ := strconv.Atoi(r.FormValue("estimate"))

	if title == "" {
		http.Error(w, "title required", 400)
		return
	}

	_, err = h.store.CreateTask(pid, title, "", priority, complexity, estimate, "", assignee, nil)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	w.Header().Set("HX-Redirect", "/tasks")
	w.WriteHeader(200)
}

func (h *Handler) apiCoordinate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "triggered"})
}
