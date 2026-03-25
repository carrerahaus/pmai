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
			labels TEXT DEFAULT '',
			assignee TEXT DEFAULT '',
			sprint_id INTEGER,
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
			role TEXT DEFAULT '',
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
			FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
			FOREIGN KEY (member_id) REFERENCES team_members(id) ON DELETE CASCADE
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
	`)
	return err
}

// --- Projects ---

func (s *Store) CreateProject(name, description string) (*models.Project, error) {
	res, err := s.db.Exec(
		"INSERT INTO projects (name, description) VALUES (?, ?)",
		name, description,
	)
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

	var projects []models.Project
	for rows.Next() {
		var p models.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Repo, &p.Status, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, nil
}

func (s *Store) GetProject(id int64) (*models.Project, error) {
	var p models.Project
	err := s.db.QueryRow(
		"SELECT id, name, description, repo, status, created_at, updated_at FROM projects WHERE id = ?", id,
	).Scan(&p.ID, &p.Name, &p.Description, &p.Repo, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetProjectByName(name string) (*models.Project, error) {
	var p models.Project
	err := s.db.QueryRow(
		"SELECT id, name, description, repo, status, created_at, updated_at FROM projects WHERE name = ?", name,
	).Scan(&p.ID, &p.Name, &p.Description, &p.Repo, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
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

// --- Tasks ---

func (s *Store) CreateTask(projectID int64, title, description, priority, labels, assignee string, sprintID *int64) (*models.Task, error) {
	var assignedAt *time.Time
	if assignee != "" {
		now := time.Now()
		assignedAt = &now
	}
	res, err := s.db.Exec(
		"INSERT INTO tasks (project_id, title, description, priority, labels, assignee, sprint_id, assigned_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		projectID, title, description, priority, labels, assignee, sprintID, assignedAt,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetTask(id)
}

func (s *Store) ListTasks(projectID int64, status, priority string, sprintID *int64) ([]models.Task, error) {
	query := "SELECT id, project_id, title, description, status, priority, labels, assignee, sprint_id, assigned_at, created_at, updated_at FROM tasks WHERE project_id = ?"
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

	var tasks []models.Task
	for rows.Next() {
		var t models.Task
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.Labels, &t.Assignee, &t.SprintID, &t.AssignedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func (s *Store) GetTask(id int64) (*models.Task, error) {
	var t models.Task
	err := s.db.QueryRow(
		"SELECT id, project_id, title, description, status, priority, labels, assignee, sprint_id, assigned_at, created_at, updated_at FROM tasks WHERE id = ?", id,
	).Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.Labels, &t.Assignee, &t.SprintID, &t.AssignedAt, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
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
	rows, err := s.db.Query(
		"SELECT status, COUNT(*) FROM tasks WHERE project_id = ? GROUP BY status", projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, nil
}

func (s *Store) RecentTasks(projectID int64, since time.Time) ([]models.Task, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, title, description, status, priority, labels, assignee, sprint_id, assigned_at, created_at, updated_at FROM tasks WHERE project_id = ? AND updated_at >= ? ORDER BY updated_at DESC",
		projectID, since,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []models.Task
	for rows.Next() {
		var t models.Task
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.Labels, &t.Assignee, &t.SprintID, &t.AssignedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func (s *Store) TasksByAssignee(projectID int64, assignee string) ([]models.Task, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, title, description, status, priority, labels, assignee, sprint_id, assigned_at, created_at, updated_at FROM tasks WHERE project_id = ? AND assignee = ? AND status != 'done' ORDER BY id",
		projectID, assignee,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []models.Task
	for rows.Next() {
		var t models.Task
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.Labels, &t.Assignee, &t.SprintID, &t.AssignedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// --- Sprints ---

func (s *Store) CreateSprint(projectID int64, name, goal, startDate, endDate string) (*models.Sprint, error) {
	res, err := s.db.Exec(
		"INSERT INTO sprints (project_id, name, goal, start_date, end_date) VALUES (?, ?, ?, ?, ?)",
		projectID, name, goal, startDate, endDate,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetSprint(id)
}

func (s *Store) ListSprints(projectID int64) ([]models.Sprint, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, name, goal, start_date, end_date, status, created_at FROM sprints WHERE project_id = ? ORDER BY id DESC", projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sprints []models.Sprint
	for rows.Next() {
		var sp models.Sprint
		if err := rows.Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.Goal, &sp.StartDate, &sp.EndDate, &sp.Status, &sp.CreatedAt); err != nil {
			return nil, err
		}
		sprints = append(sprints, sp)
	}
	return sprints, nil
}

func (s *Store) GetSprint(id int64) (*models.Sprint, error) {
	var sp models.Sprint
	err := s.db.QueryRow(
		"SELECT id, project_id, name, goal, start_date, end_date, status, created_at FROM sprints WHERE id = ?", id,
	).Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.Goal, &sp.StartDate, &sp.EndDate, &sp.Status, &sp.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &sp, nil
}

func (s *Store) GetActiveSprint(projectID int64) (*models.Sprint, error) {
	var sp models.Sprint
	err := s.db.QueryRow(
		"SELECT id, project_id, name, goal, start_date, end_date, status, created_at FROM sprints WHERE project_id = ? AND status = 'active' LIMIT 1", projectID,
	).Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.Goal, &sp.StartDate, &sp.EndDate, &sp.Status, &sp.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &sp, nil
}

func (s *Store) UpdateSprintStatus(id int64, status string) error {
	_, err := s.db.Exec("UPDATE sprints SET status = ? WHERE id = ?", status, id)
	return err
}

func (s *Store) TasksForSprint(sprintID int64) ([]models.Task, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, title, description, status, priority, labels, assignee, sprint_id, assigned_at, created_at, updated_at FROM tasks WHERE sprint_id = ? ORDER BY CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 END, id",
		sprintID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []models.Task
	for rows.Next() {
		var t models.Task
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.Labels, &t.Assignee, &t.SprintID, &t.AssignedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func (s *Store) AssignTaskToSprint(taskID, sprintID int64) error {
	_, err := s.db.Exec("UPDATE tasks SET sprint_id = ?, updated_at = ? WHERE id = ?", sprintID, time.Now(), taskID)
	return err
}

// --- Team Members ---

func (s *Store) AddTeamMember(projectID int64, name, email, github, role, pattern string) (*models.TeamMember, error) {
	res, err := s.db.Exec(
		"INSERT INTO team_members (project_id, name, email, github_handle, role, response_pattern) VALUES (?, ?, ?, ?, ?, ?)",
		projectID, name, email, github, role, pattern,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetTeamMember(id)
}

func (s *Store) GetTeamMember(id int64) (*models.TeamMember, error) {
	var m models.TeamMember
	err := s.db.QueryRow(
		"SELECT id, project_id, name, email, github_handle, role, response_pattern, created_at FROM team_members WHERE id = ?", id,
	).Scan(&m.ID, &m.ProjectID, &m.Name, &m.Email, &m.GithubHandle, &m.Role, &m.ResponsePattern, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) GetTeamMemberByName(projectID int64, name string) (*models.TeamMember, error) {
	var m models.TeamMember
	err := s.db.QueryRow(
		"SELECT id, project_id, name, email, github_handle, role, response_pattern, created_at FROM team_members WHERE project_id = ? AND name = ?", projectID, name,
	).Scan(&m.ID, &m.ProjectID, &m.Name, &m.Email, &m.GithubHandle, &m.Role, &m.ResponsePattern, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) FindMemberByGithub(projectID int64, handle string) (*models.TeamMember, error) {
	var m models.TeamMember
	err := s.db.QueryRow(
		"SELECT id, project_id, name, email, github_handle, role, response_pattern, created_at FROM team_members WHERE project_id = ? AND github_handle = ?", projectID, handle,
	).Scan(&m.ID, &m.ProjectID, &m.Name, &m.Email, &m.GithubHandle, &m.Role, &m.ResponsePattern, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) ListTeamMembers(projectID int64) ([]models.TeamMember, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, name, email, github_handle, role, response_pattern, created_at FROM team_members WHERE project_id = ? ORDER BY name", projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []models.TeamMember
	for rows.Next() {
		var m models.TeamMember
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.Name, &m.Email, &m.GithubHandle, &m.Role, &m.ResponsePattern, &m.CreatedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, nil
}

func (s *Store) RemoveTeamMember(id int64) error {
	_, err := s.db.Exec("DELETE FROM team_members WHERE id = ?", id)
	return err
}

// --- Messages ---

func (s *Store) SaveMessage(projectID, taskID, memberID int64, memberName, content, msgType string, attempt int) (*models.Message, error) {
	res, err := s.db.Exec(
		"INSERT INTO messages (project_id, task_id, member_id, member_name, content, msg_type, attempt) VALUES (?, ?, ?, ?, ?, ?, ?)",
		projectID, taskID, memberID, memberName, content, msgType, attempt,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	var m models.Message
	err = s.db.QueryRow(
		"SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE id = ?", id,
	).Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
	return &m, err
}

func (s *Store) SaveMessageAt(projectID, taskID, memberID int64, memberName, content, msgType string, attempt int, sentAt time.Time) (*models.Message, error) {
	res, err := s.db.Exec(
		"INSERT INTO messages (project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		projectID, taskID, memberID, memberName, content, msgType, attempt, sentAt,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	var m models.Message
	err = s.db.QueryRow(
		"SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE id = ?", id,
	).Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
	return &m, err
}

func (s *Store) AcknowledgeMessage(id int64) error {
	now := time.Now()
	_, err := s.db.Exec("UPDATE messages SET acknowledged_at = ? WHERE id = ?", now, id)
	return err
}

func (s *Store) LastMessageForTask(taskID, memberID int64) (*models.Message, error) {
	var m models.Message
	err := s.db.QueryRow(
		"SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE task_id = ? AND member_id = ? ORDER BY sent_at DESC LIMIT 1",
		taskID, memberID,
	).Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (s *Store) MessagesForProject(projectID int64) ([]models.Message, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, task_id, member_id, member_name, content, msg_type, attempt, sent_at, acknowledged_at FROM messages WHERE project_id = ? ORDER BY sent_at DESC", projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []models.Message
	for rows.Next() {
		var m models.Message
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.TaskID, &m.MemberID, &m.MemberName, &m.Content, &m.MsgType, &m.Attempt, &m.SentAt, &m.AcknowledgedAt); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, nil
}

// --- Git Commits ---

func (s *Store) SaveCommit(projectID int64, sha, author, message string, timestamp time.Time) error {
	_, err := s.db.Exec(
		"INSERT OR IGNORE INTO git_commits (project_id, sha, author, message, timestamp) VALUES (?, ?, ?, ?, ?)",
		projectID, sha, author, message, timestamp,
	)
	return err
}

func (s *Store) ListCommits(projectID int64, limit int) ([]models.GitCommit, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, sha, author, message, timestamp, synced_at FROM git_commits WHERE project_id = ? ORDER BY timestamp DESC LIMIT ?",
		projectID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var commits []models.GitCommit
	for rows.Next() {
		var c models.GitCommit
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.SHA, &c.Author, &c.Message, &c.Timestamp, &c.SyncedAt); err != nil {
			return nil, err
		}
		commits = append(commits, c)
	}
	return commits, nil
}

func (s *Store) CommitExists(sha string) bool {
	var id int64
	err := s.db.QueryRow("SELECT id FROM git_commits WHERE sha = ?", sha).Scan(&id)
	return err == nil
}

// --- Helpers ---

func (s *Store) AllTasksForProject(projectID int64) ([]models.Task, error) {
	return s.ListTasks(projectID, "", "", nil)
}

func (s *Store) ProjectSummary(projectID int64) (string, error) {
	p, err := s.GetProject(projectID)
	if err != nil {
		return "", err
	}

	tasks, err := s.AllTasksForProject(projectID)
	if err != nil {
		return "", err
	}

	sprints, err := s.ListSprints(projectID)
	if err != nil {
		return "", err
	}

	members, err := s.ListTeamMembers(projectID)
	if err != nil {
		return "", err
	}

	summary := fmt.Sprintf("Project: %s\nDescription: %s\nRepo: %s\nStatus: %s\n\n", p.Name, p.Description, p.Repo, p.Status)

	if len(members) > 0 {
		summary += "Team:\n"
		for _, m := range members {
			summary += fmt.Sprintf("  - %s (%s) @%s [%s responder]\n", m.Name, m.Role, m.GithubHandle, m.ResponsePattern)
		}
		summary += "\n"
	}

	summary += fmt.Sprintf("Total Tasks: %d\n", len(tasks))
	statusCounts := make(map[string]int)
	for _, t := range tasks {
		statusCounts[t.Status]++
	}
	for s, c := range statusCounts {
		summary += fmt.Sprintf("  %s: %d\n", s, c)
	}

	summary += fmt.Sprintf("\nSprints: %d\n", len(sprints))
	for _, sp := range sprints {
		summary += fmt.Sprintf("  - %s [%s] %s to %s\n", sp.Name, sp.Status, sp.StartDate, sp.EndDate)
	}

	summary += "\nTasks:\n"
	for _, t := range tasks {
		summary += fmt.Sprintf("  #%d [%s] [%s] %s", t.ID, t.Status, t.Priority, t.Title)
		if t.Assignee != "" {
			summary += fmt.Sprintf(" (@%s)", t.Assignee)
		}
		if t.Labels != "" {
			summary += fmt.Sprintf(" {%s}", t.Labels)
		}
		summary += "\n"
	}

	return summary, nil
}
