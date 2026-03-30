package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/carrerahaus/pmai/internal/models"
)

type Store struct {
	db *sql.DB
}

func New() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".pmai")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	dbPath := filepath.Join(dir, "pmai.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	db.Exec("PRAGMA foreign_keys = ON")

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	db.Exec("ALTER TABLE tasks ADD COLUMN completion_criteria TEXT DEFAULT ''")
	db.Exec("CREATE TABLE IF NOT EXISTS bot_state (key TEXT PRIMARY KEY, value TEXT DEFAULT '')")
	db.Exec("CREATE TABLE IF NOT EXISTS commitments (id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL, task_id INTEGER NOT NULL, member_discord_id TEXT NOT NULL, committed_at DATETIME DEFAULT CURRENT_TIMESTAMP, due_at DATETIME NOT NULL, reminded BOOLEAN DEFAULT FALSE)")
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT UNIQUE NOT NULL,
			description TEXT DEFAULT '',
			repo TEXT DEFAULT '',
			status TEXT DEFAULT 'active',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS sprints (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			goal TEXT DEFAULT '',
			start_date TEXT DEFAULT '',
			end_date TEXT DEFAULT '',
			status TEXT DEFAULT 'planning',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			description TEXT DEFAULT '',
			status TEXT DEFAULT 'backlog',
			priority TEXT DEFAULT 'medium',
			complexity TEXT DEFAULT 'moderate',
			estimate INTEGER DEFAULT 0,
			labels TEXT DEFAULT '',
			assignee TEXT DEFAULT '',
			sprint_id INTEGER,
			due_date TEXT DEFAULT '',
			completion_criteria TEXT DEFAULT '',
			assigned_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
			FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE SET NULL
		);
		CREATE TABLE IF NOT EXISTS team_members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			email TEXT DEFAULT '',
			github_handle TEXT DEFAULT '',
			discord_id TEXT DEFAULT '',
			role TEXT DEFAULT '',
			skill_level TEXT DEFAULT 'mid',
			response_pattern TEXT DEFAULT 'normal',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			task_id INTEGER NOT NULL,
			member_id INTEGER NOT NULL,
			member_name TEXT DEFAULT '',
			content TEXT NOT NULL,
			msg_type TEXT DEFAULT 'info',
			attempt INTEGER DEFAULT 0,
			sent_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			acknowledged_at DATETIME,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS git_commits (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			sha TEXT UNIQUE NOT NULL,
			author TEXT DEFAULT '',
			message TEXT DEFAULT '',
			timestamp DATETIME,
			synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS member_schedules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			member_id INTEGER NOT NULL UNIQUE,
			timezone TEXT DEFAULT 'UTC',
			work_start TEXT DEFAULT '09:00',
			work_end TEXT DEFAULT '18:00',
			work_days TEXT DEFAULT 'mon,tue,wed,thu,fri',
			hours_per_week INTEGER DEFAULT 40,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (member_id) REFERENCES team_members(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS days_off (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			member_id INTEGER NOT NULL,
			date TEXT NOT NULL,
			reason TEXT DEFAULT '',
			FOREIGN KEY (member_id) REFERENCES team_members(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS checkins (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			scheduled_at DATETIME NOT NULL,
			duration INTEGER DEFAULT 15,
			attendees TEXT DEFAULT '',
			agenda TEXT DEFAULT '',
			status TEXT DEFAULT 'scheduled',
			reason TEXT DEFAULT '',
			notes TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS task_dependencies (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id INTEGER NOT NULL,
			depends_on_task_id INTEGER NOT NULL,
			dep_type TEXT DEFAULT 'blocks',
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
			FOREIGN KEY (depends_on_task_id) REFERENCES tasks(id) ON DELETE CASCADE,
			UNIQUE(task_id, depends_on_task_id)
		);
		CREATE TABLE IF NOT EXISTS decisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			context TEXT DEFAULT '',
			decision TEXT DEFAULT '',
			decided_by TEXT DEFAULT '',
			decided_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS milestones (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			description TEXT DEFAULT '',
			target_date TEXT DEFAULT '',
			status TEXT DEFAULT 'active',
			completed_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS risks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			impact TEXT DEFAULT 'medium',
			likelihood TEXT DEFAULT 'medium',
			status TEXT DEFAULT 'open',
			mitigation TEXT DEFAULT '',
			owner TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			resolved_at DATETIME,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS bot_state (
			key TEXT PRIMARY KEY,
			value TEXT DEFAULT ''
		);
		CREATE TABLE IF NOT EXISTS commitments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			task_id INTEGER NOT NULL,
			member_discord_id TEXT NOT NULL,
			committed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			due_at DATETIME NOT NULL,
			reminded BOOLEAN DEFAULT FALSE,
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		);
		CREATE TABLE IF NOT EXISTS time_entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id INTEGER NOT NULL,
			member_id INTEGER DEFAULT 0,
			started_at DATETIME NOT NULL,
			ended_at DATETIME,
			duration INTEGER DEFAULT 0,
			note TEXT DEFAULT '',
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		);
	`)
	return err
}

// ─── Projects ────────────────────────────────────────────

func (s *Store) CreateProject(name, description string) (*models.Project, error) {
	res, err := s.db.Exec("INSERT INTO projects (name, description) VALUES (?, ?)", name, description)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetProject(id)
}

func (s *Store) ListProjects(status string) ([]models.Project, error) {
	query := "SELECT id, name, description, repo, status, created_at, updated_at FROM projects"
	var args []any
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, status)
	}
	query += " ORDER BY name"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Project
	for rows.Next() {
		var p models.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Repo, &p.Status, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) GetProject(id int64) (*models.Project, error) {
	var p models.Project
	err := s.db.QueryRow("SELECT id, name, description, repo, status, created_at, updated_at FROM projects WHERE id = ?", id).
		Scan(&p.ID, &p.Name, &p.Description, &p.Repo, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	return &p, err
}

func (s *Store) GetProjectByName(name string) (*models.Project, error) {
	var p models.Project
	err := s.db.QueryRow("SELECT id, name, description, repo, status, created_at, updated_at FROM projects WHERE name = ?", name).
		Scan(&p.ID, &p.Name, &p.Description, &p.Repo, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	return &p, err
}

func (s *Store) DeleteProject(id int64) error {
	_, err := s.db.Exec("DELETE FROM projects WHERE id = ?", id)
	return err
}

func (s *Store) ArchiveProject(id int64) error {
	_, err := s.db.Exec("UPDATE projects SET status = 'archived', updated_at = ? WHERE id = ?", time.Now(), id)
	return err
}

func (s *Store) LinkRepo(id int64, repo string) error {
	_, err := s.db.Exec("UPDATE projects SET repo = ?, updated_at = ? WHERE id = ?", repo, time.Now(), id)
	return err
}

// ─── Tasks ───────────────────────────────────────────────

const taskCols = "id, project_id, title, description, status, priority, complexity, estimate, labels, assignee, sprint_id, due_date, completion_criteria, assigned_at, created_at, updated_at"

func scanTask(row interface{ Scan(...any) error }) (*models.Task, error) {
	var t models.Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority,
		&t.Complexity, &t.Estimate, &t.Labels, &t.Assignee, &t.SprintID, &t.DueDate, &t.CompletionCriteria, &t.AssignedAt,
		&t.CreatedAt, &t.UpdatedAt)
	return &t, err
}

func scanTasks(rows *sql.Rows) ([]models.Task, error) {
	var out []models.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, nil
}

func (s *Store) CreateTask(projectID int64, title, description, priority, complexity string, estimate int, labels, assignee string, sprintID *int64, dueDate ...string) (*models.Task, error) {
	if complexity == "" {
		complexity = "moderate"
	}
	var assignedAt *time.Time
	if assignee != "" {
		now := time.Now()
		assignedAt = &now
	}
	due := ""
	if len(dueDate) > 0 {
		due = dueDate[0]
	}
	res, err := s.db.Exec(
		"INSERT INTO tasks (project_id, title, description, priority, complexity, estimate, labels, assignee, sprint_id, due_date, assigned_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)",
		projectID, title, description, priority, complexity, estimate, labels, assignee, sprintID, due, assignedAt)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetTask(id)
}

func (s *Store) ListTasks(projectID int64, status, priority string, sprintID *int64) ([]models.Task, error) {
	query := "SELECT " + taskCols + " FROM tasks WHERE project_id = ?"
	args := []any{projectID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	if priority != "" {
		query += " AND priority = ?"
		args = append(args, priority)
	}
	if sprintID != nil {
		query += " AND sprint_id = ?"
		args = append(args, *sprintID)
	}
	query += " ORDER BY CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 END, id"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (s *Store) GetTask(id int64) (*models.Task, error) {
	return scanTask(s.db.QueryRow("SELECT "+taskCols+" FROM tasks WHERE id = ?", id))
}

func (s *Store) UpdateTaskStatus(id int64, status string) error {
	_, err := s.db.Exec("UPDATE tasks SET status = ?, updated_at = ? WHERE id = ?", status, time.Now(), id)
	return err
}

func (s *Store) UpdateTask(id int64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	query := "UPDATE tasks SET "
	var args []any
	first := true
	for k, v := range fields {
		if !first {
			query += ", "
		}
		query += k + " = ?"
		args = append(args, v)
		first = false
	}
	query += ", updated_at = ? WHERE id = ?"
	args = append(args, time.Now(), id)
	_, err := s.db.Exec(query, args...)
	return err
}

func (s *Store) AssignTask(id int64, assignee string) error {
	now := time.Now()
	_, err := s.db.Exec("UPDATE tasks SET assignee = ?, assigned_at = ?, updated_at = ? WHERE id = ?", assignee, now, now, id)
	return err
}

func (s *Store) DeleteTask(id int64) error {
	_, err := s.db.Exec("DELETE FROM tasks WHERE id = ?", id)
	return err
}

func (s *Store) CountTasksByStatus(projectID int64) (map[string]int, error) {
	rows, err := s.db.Query("SELECT status, COUNT(*) FROM tasks WHERE project_id = ? GROUP BY status", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var st string
		var c int
		rows.Scan(&st, &c)
		counts[st] = c
	}
	return counts, nil
}

func (s *Store) RecentTasks(projectID int64, since time.Time) ([]models.Task, error) {
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE project_id = ? AND updated_at >= ? ORDER BY updated_at DESC", projectID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (s *Store) TasksByAssignee(projectID int64, assignee string) ([]models.Task, error) {
	// Match exact or as part of comma-separated list
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE project_id = ? AND (assignee = ? OR assignee LIKE ? OR assignee LIKE ? OR assignee LIKE ?) AND status != 'done' ORDER BY id",
		projectID, assignee, assignee+",%", "%, "+assignee+",%", "%, "+assignee)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (s *Store) AllTasksForProject(projectID int64) ([]models.Task, error) {
	return s.ListTasks(projectID, "", "", nil)
}

func (s *Store) SprintVelocity(sprintID int64) (done int, total int) {
	rows, err := s.db.Query("SELECT status, estimate FROM tasks WHERE sprint_id = ?", sprintID)
	if err != nil {
		return 0, 0
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var est int
		rows.Scan(&st, &est)
		total += est
		if st == "done" {
			done += est
		}
	}
	return
}

// ─── Sprints ─────────────────────────────────────────────

func (s *Store) CreateSprint(projectID int64, name, goal, startDate, endDate string) (*models.Sprint, error) {
	res, err := s.db.Exec("INSERT INTO sprints (project_id, name, goal, start_date, end_date) VALUES (?,?,?,?,?)",
		projectID, name, goal, startDate, endDate)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetSprint(id)
}

func (s *Store) ListSprints(projectID int64) ([]models.Sprint, error) {
	rows, err := s.db.Query("SELECT id, project_id, name, goal, start_date, end_date, status, created_at FROM sprints WHERE project_id = ? ORDER BY id DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Sprint
	for rows.Next() {
		var sp models.Sprint
		rows.Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.Goal, &sp.StartDate, &sp.EndDate, &sp.Status, &sp.CreatedAt)
		out = append(out, sp)
	}
	return out, nil
}

func (s *Store) GetSprint(id int64) (*models.Sprint, error) {
	var sp models.Sprint
	err := s.db.QueryRow("SELECT id, project_id, name, goal, start_date, end_date, status, created_at FROM sprints WHERE id = ?", id).
		Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.Goal, &sp.StartDate, &sp.EndDate, &sp.Status, &sp.CreatedAt)
	return &sp, err
}

func (s *Store) GetActiveSprint(projectID int64) (*models.Sprint, error) {
	var sp models.Sprint
	err := s.db.QueryRow("SELECT id, project_id, name, goal, start_date, end_date, status, created_at FROM sprints WHERE project_id = ? AND status = 'active' LIMIT 1", projectID).
		Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.Goal, &sp.StartDate, &sp.EndDate, &sp.Status, &sp.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &sp, err
}

func (s *Store) UpdateSprintStatus(id int64, status string) error {
	_, err := s.db.Exec("UPDATE sprints SET status = ? WHERE id = ?", status, id)
	return err
}

func (s *Store) TasksForSprint(sprintID int64) ([]models.Task, error) {
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE sprint_id = ? ORDER BY CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 END, id", sprintID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (s *Store) AssignTaskToSprint(taskID, sprintID int64) error {
	_, err := s.db.Exec("UPDATE tasks SET sprint_id = ?, updated_at = ? WHERE id = ?", sprintID, time.Now(), taskID)
	return err
}

// ─── Team Members ────────────────────────────────────────

const memberCols = "id, project_id, name, email, github_handle, discord_id, role, skill_level, response_pattern, created_at"

func scanMember(row interface{ Scan(...any) error }) (*models.TeamMember, error) {
	var m models.TeamMember
	err := row.Scan(&m.ID, &m.ProjectID, &m.Name, &m.Email, &m.GithubHandle, &m.DiscordID, &m.Role, &m.SkillLevel, &m.ResponsePattern, &m.CreatedAt)
	return &m, err
}

func (s *Store) AddTeamMember(projectID int64, name, email, github, role, skillLevel, pattern string) (*models.TeamMember, error) {
	if skillLevel == "" {
		skillLevel = "mid"
	}
	res, err := s.db.Exec("INSERT INTO team_members (project_id, name, email, github_handle, role, skill_level, response_pattern) VALUES (?,?,?,?,?,?,?)",
		projectID, name, email, github, role, skillLevel, pattern)
	return s.finishAddMember(res, err)
}

func (s *Store) SetDiscordID(memberID int64, discordID string) error {
	_, err := s.db.Exec("UPDATE team_members SET discord_id = ? WHERE id = ?", discordID, memberID)
	return err
}

func (s *Store) finishAddMember(res interface{ LastInsertId() (int64, error) }, err error) (*models.TeamMember, error) {
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetTeamMember(id)
}

func (s *Store) GetTeamMember(id int64) (*models.TeamMember, error) {
	return scanMember(s.db.QueryRow("SELECT "+memberCols+" FROM team_members WHERE id = ?", id))
}

func (s *Store) GetTeamMemberByName(projectID int64, name string) (*models.TeamMember, error) {
	return scanMember(s.db.QueryRow("SELECT "+memberCols+" FROM team_members WHERE project_id = ? AND name = ?", projectID, name))
}

func (s *Store) FindMemberByGithub(projectID int64, handle string) (*models.TeamMember, error) {
	return scanMember(s.db.QueryRow("SELECT "+memberCols+" FROM team_members WHERE project_id = ? AND github_handle = ?", projectID, handle))
}

func (s *Store) GetTeamMemberByDiscordID(projectID int64, discordID string) (*models.TeamMember, error) {
	return scanMember(s.db.QueryRow("SELECT "+memberCols+" FROM team_members WHERE project_id = ? AND discord_id = ?", projectID, discordID))
}

// ResolveDiscordID resolves a name, github handle, or discord ID to a Discord ID
func (s *Store) ResolveDiscordID(projectID int64, identifier string) string {
	// Already a Discord ID (numeric, >15 chars)
	if len(identifier) > 15 {
		allDigits := true
		for _, c := range identifier {
			if c < '0' || c > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return identifier
		}
	}
	// Strip @ prefix
	clean := identifier
	if len(clean) > 0 && clean[0] == '@' {
		clean = clean[1:]
	}
	// Try by name
	if m, err := s.GetTeamMemberByName(projectID, clean); err == nil && m.DiscordID != "" {
		return m.DiscordID
	}
	// Try by github handle
	if m, err := s.FindMemberByGithub(projectID, clean); err == nil && m.DiscordID != "" {
		return m.DiscordID
	}
	// Try partial name match
	var discordID string
	s.db.QueryRow("SELECT discord_id FROM team_members WHERE project_id = ? AND (name LIKE ? OR name LIKE ?) AND discord_id != ''",
		projectID, clean+"%", "% "+clean+"%").Scan(&discordID)
	if discordID != "" {
		return discordID
	}
	return identifier // return as-is if can't resolve
}

// DisplayName resolves a Discord ID to a display name
func (s *Store) DisplayName(projectID int64, discordID string) string {
	if discordID == "" {
		return ""
	}
	var name string
	s.db.QueryRow("SELECT name FROM team_members WHERE project_id = ? AND discord_id = ?", projectID, discordID).Scan(&name)
	if name != "" {
		return name
	}
	return discordID // fallback to raw ID
}

func (s *Store) ListTeamMembers(projectID int64) ([]models.TeamMember, error) {
	rows, err := s.db.Query("SELECT "+memberCols+" FROM team_members WHERE project_id = ? ORDER BY name", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.TeamMember
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, nil
}

func (s *Store) RemoveTeamMember(id int64) error {
	_, err := s.db.Exec("DELETE FROM team_members WHERE id = ?", id)
	return err
}

// ─── Messages ────────────────────────────────────────────

func (s *Store) SaveMessage(projectID, taskID, memberID int64, memberName, content, msgType string, attempt int) (*models.Message, error) {
	return s.SaveMessageAt(projectID, taskID, memberID, memberName, content, msgType, attempt, time.Now())
}

func (s *Store) SaveMessageAt(projectID, taskID, memberID int64, memberName, content, msgType string, attempt int, sentAt time.Time) (*models.Message, error) {
	res, err := s.db.Exec("INSERT INTO messages (project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at) VALUES (?,?,?,?,?,?,?,?)",
		projectID, taskID, memberID, memberName, content, msgType, attempt, sentAt)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	var m models.Message
	s.db.QueryRow("SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE id = ?", id).
		Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
	return &m, nil
}

func (s *Store) AcknowledgeMessage(id int64) error {
	_, err := s.db.Exec("UPDATE messages SET acknowledged_at = ? WHERE id = ?", time.Now(), id)
	return err
}

func (s *Store) LastMessageForTask(taskID, memberID int64) (*models.Message, error) {
	var m models.Message
	err := s.db.QueryRow("SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE task_id = ? AND member_id = ? ORDER BY sent_at DESC LIMIT 1", taskID, memberID).
		Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &m, err
}

func (s *Store) MessagesForTask(taskID int64) ([]models.Message, error) {
	rows, err := s.db.Query("SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE task_id = ? ORDER BY sent_at DESC", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Message
	for rows.Next() {
		var m models.Message
		rows.Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) MessagesForProject(projectID int64) ([]models.Message, error) {
	rows, err := s.db.Query("SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE project_id = ? ORDER BY sent_at DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Message
	for rows.Next() {
		var m models.Message
		rows.Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
		out = append(out, m)
	}
	return out, nil
}

// ─── Git Commits ─────────────────────────────────────────

func (s *Store) SaveCommit(projectID int64, sha, author, message string, timestamp time.Time) error {
	_, err := s.db.Exec("INSERT OR IGNORE INTO git_commits (project_id, sha, author, message, timestamp) VALUES (?,?,?,?,?)",
		projectID, sha, author, message, timestamp)
	return err
}

func (s *Store) ListCommits(projectID int64, limit int) ([]models.GitCommit, error) {
	rows, err := s.db.Query("SELECT id, project_id, sha, author, message, timestamp, synced_at FROM git_commits WHERE project_id = ? ORDER BY timestamp DESC LIMIT ?", projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.GitCommit
	for rows.Next() {
		var c models.GitCommit
		rows.Scan(&c.ID, &c.ProjectID, &c.SHA, &c.Author, &c.Message, &c.Timestamp, &c.SyncedAt)
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) CommitExists(sha string) bool {
	var id int64
	return s.db.QueryRow("SELECT id FROM git_commits WHERE sha = ?", sha).Scan(&id) == nil
}

// ─── Summary Helper ──────────────────────────────────────

func (s *Store) ProjectSummary(projectID int64) (string, error) {
	p, err := s.GetProject(projectID)
	if err != nil {
		return "", err
	}
	tasks, _ := s.AllTasksForProject(projectID)
	sprints, _ := s.ListSprints(projectID)
	members, _ := s.ListTeamMembers(projectID)
	deps, _ := s.ListDependencies(projectID)
	milestones, _ := s.ListMilestones(projectID)
	risks, _ := s.ListRisks(projectID, "open")

	out := fmt.Sprintf("Project: %s\nDescription: %s\nRepo: %s\nStatus: %s\n\n", p.Name, p.Description, p.Repo, p.Status)

	if len(members) > 0 {
		out += "Team:\n"
		for _, m := range members {
			sched, _ := s.GetSchedule(m.ID)
			tz := ""
			if sched != nil {
				tz = fmt.Sprintf(" [%s %s-%s]", sched.Timezone, sched.WorkStart, sched.WorkEnd)
			}
			out += fmt.Sprintf("  - %s (%s, %s) github:@%s discord_id:%s [%s responder]%s\n", m.Name, m.Role, m.SkillLevel, m.GithubHandle, m.DiscordID, m.ResponsePattern, tz)
		}
		out += "\n"
	}

	out += fmt.Sprintf("Total Tasks: %d\n", len(tasks))
	statusCounts := make(map[string]int)
	totalPts, donePts := 0, 0
	for _, t := range tasks {
		statusCounts[t.Status]++
		totalPts += t.Estimate
		if t.Status == "done" {
			donePts += t.Estimate
		}
	}
	for st, c := range statusCounts {
		out += fmt.Sprintf("  %s: %d\n", st, c)
	}
	if totalPts > 0 {
		out += fmt.Sprintf("Story Points: %d/%d completed\n", donePts, totalPts)
	}

	if len(sprints) > 0 {
		out += fmt.Sprintf("\nSprints: %d\n", len(sprints))
		for _, sp := range sprints {
			out += fmt.Sprintf("  - %s [%s] %s to %s\n", sp.Name, sp.Status, sp.StartDate, sp.EndDate)
		}
	}

	if len(milestones) > 0 {
		out += "\nMilestones:\n"
		for _, ms := range milestones {
			out += fmt.Sprintf("  - %s [%s] target: %s\n", ms.Title, ms.Status, ms.TargetDate)
		}
	}

	if len(risks) > 0 {
		out += fmt.Sprintf("\nOpen Risks: %d\n", len(risks))
		for _, r := range risks {
			out += fmt.Sprintf("  - %s (impact: %s, likelihood: %s)\n", r.Title, r.Impact, r.Likelihood)
		}
	}

	out += "\nTasks:\n"
	for _, t := range tasks {
		out += fmt.Sprintf("  #%d [%s] [%s] [%s] %s (%dpts)", t.ID, t.Status, t.Priority, t.Complexity, t.Title, t.Estimate)
		if t.Assignee != "" {
			out += fmt.Sprintf(" (assignee:%s name:%s)", t.Assignee, s.DisplayName(projectID, t.Assignee))
		}
		out += "\n"
	}

	if len(deps) > 0 {
		out += "\nDependencies:\n"
		for _, d := range deps {
			out += fmt.Sprintf("  #%d %s #%d\n", d.TaskID, d.DepType, d.DependsOnTaskID)
		}
	}

	return out, nil
}

// SetCompletionCriteria sets the completion criteria for a task
func (s *Store) SetCompletionCriteria(taskID int64, criteria string) error {
	_, err := s.db.Exec("UPDATE tasks SET completion_criteria = ?, updated_at = ? WHERE id = ?", criteria, time.Now(), taskID)
	return err
}

// TasksWithCriteria returns open tasks for an assignee that have completion criteria
func (s *Store) TasksWithCriteria(projectID int64, assignee string) ([]models.Task, error) {
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE project_id = ? AND (assignee = ? OR assignee LIKE ? OR assignee LIKE ? OR assignee LIKE ?) AND status != 'done' AND completion_criteria != '' ORDER BY id",
		projectID, assignee, assignee+",%", "%, "+assignee+",%", "%, "+assignee)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

// SaveCommitment stores a time commitment for a task
func (s *Store) SaveCommitment(projectID, taskID int64, memberDiscordID string, dueAt time.Time) error {
	// Delete old commitments for this task+member
	s.db.Exec("DELETE FROM commitments WHERE task_id = ? AND member_discord_id = ?", taskID, memberDiscordID)
	_, err := s.db.Exec("INSERT INTO commitments (project_id, task_id, member_discord_id, due_at) VALUES (?,?,?,?)",
		projectID, taskID, memberDiscordID, dueAt)
	return err
}

// ExpiredCommitments returns commitments past due where task is not done and not yet reminded
func (s *Store) ExpiredCommitments(projectID int64) ([]Commitment, error) {
	rows, err := s.db.Query(`SELECT c.id, c.project_id, c.task_id, c.member_discord_id, c.due_at, t.title
		FROM commitments c JOIN tasks t ON t.id = c.task_id
		WHERE c.project_id = ? AND c.due_at <= ? AND c.reminded = FALSE AND t.status != 'done'
		ORDER BY c.due_at`, projectID, time.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Commitment
	for rows.Next() {
		var c Commitment
		rows.Scan(&c.ID, &c.ProjectID, &c.TaskID, &c.MemberDiscordID, &c.DueAt, &c.TaskTitle)
		out = append(out, c)
	}
	return out, nil
}

// MarkCommitmentReminded marks a commitment as reminded
func (s *Store) MarkCommitmentReminded(id int64) error {
	_, err := s.db.Exec("UPDATE commitments SET reminded = TRUE WHERE id = ?", id)
	return err
}

// HasActiveCommitment checks if a member has an active (not expired) commitment for a task
func (s *Store) HasActiveCommitment(taskID int64, memberDiscordID string) bool {
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM commitments WHERE task_id = ? AND member_discord_id = ? AND due_at > ? AND reminded = FALSE",
		taskID, memberDiscordID, time.Now()).Scan(&count)
	return count > 0
}

type Commitment struct {
	ID              int64
	ProjectID       int64
	TaskID          int64
	MemberDiscordID string
	DueAt           time.Time
	TaskTitle       string
}

// GetState retrieves a persisted bot state value
func (s *Store) GetState(key string) string {
	var val string
	s.db.QueryRow("SELECT value FROM bot_state WHERE key = ?", key).Scan(&val)
	return val
}

// SetState persists a bot state value
func (s *Store) SetState(key, value string) {
	s.db.Exec("INSERT INTO bot_state (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
}
