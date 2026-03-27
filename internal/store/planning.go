package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/carrerahaus/pmai/internal/models"
)

// ─── Task Dependencies ──────────────────────────────────

func (s *Store) AddDependency(taskID, dependsOn int64, depType string) error {
	_, err := s.db.Exec("INSERT OR IGNORE INTO task_dependencies (task_id, depends_on_task_id, dep_type) VALUES (?,?,?)", taskID, dependsOn, depType)
	return err
}

func (s *Store) RemoveDependency(taskID, dependsOn int64) error {
	_, err := s.db.Exec("DELETE FROM task_dependencies WHERE task_id = ? AND depends_on_task_id = ?", taskID, dependsOn)
	return err
}

func (s *Store) GetBlockers(taskID int64) ([]models.Task, error) {
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE id IN (SELECT depends_on_task_id FROM task_dependencies WHERE task_id = ? AND dep_type = 'blocks') AND status != 'done'", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func (s *Store) IsBlocked(taskID int64) bool {
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM task_dependencies td JOIN tasks t ON t.id = td.depends_on_task_id WHERE td.task_id = ? AND td.dep_type = 'blocks' AND t.status != 'done'", taskID).Scan(&count)
	return count > 0
}

func (s *Store) ListDependencies(projectID int64) ([]models.TaskDependency, error) {
	rows, err := s.db.Query("SELECT td.id, td.task_id, td.depends_on_task_id, td.dep_type FROM task_dependencies td JOIN tasks t ON t.id = td.task_id WHERE t.project_id = ?", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.TaskDependency
	for rows.Next() {
		var d models.TaskDependency
		rows.Scan(&d.ID, &d.TaskID, &d.DependsOnTaskID, &d.DepType)
		out = append(out, d)
	}
	return out, nil
}

// ─── Decisions ──────────────────────────────────────────

func (s *Store) AddDecision(projectID int64, title, ctx, decision, decidedBy string) (*models.Decision, error) {
	res, err := s.db.Exec("INSERT INTO decisions (project_id, title, context, decision, decided_by) VALUES (?,?,?,?,?)",
		projectID, title, ctx, decision, decidedBy)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	var d models.Decision
	s.db.QueryRow("SELECT id, project_id, title, context, decision, decided_by, decided_at FROM decisions WHERE id = ?", id).
		Scan(&d.ID, &d.ProjectID, &d.Title, &d.Context, &d.Decision, &d.DecidedBy, &d.DecidedAt)
	return &d, nil
}

func (s *Store) ListDecisions(projectID int64) ([]models.Decision, error) {
	rows, err := s.db.Query("SELECT id, project_id, title, context, decision, decided_by, decided_at FROM decisions WHERE project_id = ? ORDER BY decided_at DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Decision
	for rows.Next() {
		var d models.Decision
		rows.Scan(&d.ID, &d.ProjectID, &d.Title, &d.Context, &d.Decision, &d.DecidedBy, &d.DecidedAt)
		out = append(out, d)
	}
	return out, nil
}

// ─── Milestones ─────────────────────────────────────────

func (s *Store) CreateMilestone(projectID int64, title, description, targetDate string) (*models.Milestone, error) {
	res, err := s.db.Exec("INSERT INTO milestones (project_id, title, description, target_date) VALUES (?,?,?,?)",
		projectID, title, description, targetDate)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetMilestone(id)
}

func (s *Store) GetMilestone(id int64) (*models.Milestone, error) {
	var m models.Milestone
	err := s.db.QueryRow("SELECT id, project_id, title, description, target_date, status, completed_at, created_at FROM milestones WHERE id = ?", id).
		Scan(&m.ID, &m.ProjectID, &m.Title, &m.Description, &m.TargetDate, &m.Status, &m.CompletedAt, &m.CreatedAt)
	return &m, err
}

func (s *Store) ListMilestones(projectID int64) ([]models.Milestone, error) {
	rows, err := s.db.Query("SELECT id, project_id, title, description, target_date, status, completed_at, created_at FROM milestones WHERE project_id = ? ORDER BY target_date", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Milestone
	for rows.Next() {
		var m models.Milestone
		rows.Scan(&m.ID, &m.ProjectID, &m.Title, &m.Description, &m.TargetDate, &m.Status, &m.CompletedAt, &m.CreatedAt)
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) CompleteMilestone(id int64) error {
	now := time.Now()
	_, err := s.db.Exec("UPDATE milestones SET status = 'completed', completed_at = ? WHERE id = ?", now, id)
	return err
}

// ─── Risks ──────────────────────────────────────────────

func (s *Store) AddRisk(projectID int64, title, impact, likelihood, mitigation, owner string) (*models.Risk, error) {
	res, err := s.db.Exec("INSERT INTO risks (project_id, title, impact, likelihood, mitigation, owner) VALUES (?,?,?,?,?,?)",
		projectID, title, impact, likelihood, mitigation, owner)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetRisk(id)
}

func (s *Store) GetRisk(id int64) (*models.Risk, error) {
	var r models.Risk
	err := s.db.QueryRow("SELECT id, project_id, title, impact, likelihood, status, mitigation, owner, created_at, resolved_at FROM risks WHERE id = ?", id).
		Scan(&r.ID, &r.ProjectID, &r.Title, &r.Impact, &r.Likelihood, &r.Status, &r.Mitigation, &r.Owner, &r.CreatedAt, &r.ResolvedAt)
	return &r, err
}

func (s *Store) ListRisks(projectID int64, status string) ([]models.Risk, error) {
	query := "SELECT id, project_id, title, impact, likelihood, status, mitigation, owner, created_at, resolved_at FROM risks WHERE project_id = ?"
	args := []any{projectID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY CASE impact WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 END"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Risk
	for rows.Next() {
		var r models.Risk
		rows.Scan(&r.ID, &r.ProjectID, &r.Title, &r.Impact, &r.Likelihood, &r.Status, &r.Mitigation, &r.Owner, &r.CreatedAt, &r.ResolvedAt)
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) ResolveRisk(id int64) error {
	now := time.Now()
	_, err := s.db.Exec("UPDATE risks SET status = 'resolved', resolved_at = ? WHERE id = ?", now, id)
	return err
}

// ─── Time Entries ───────────────────────────────────────

func (s *Store) StartTimer(taskID, memberID int64) (*models.TimeEntry, error) {
	// Stop any running timer first
	s.db.Exec("UPDATE time_entries SET ended_at = ?, duration = CAST((julianday(?) - julianday(started_at)) * 1440 AS INTEGER) WHERE task_id = ? AND member_id = ? AND ended_at IS NULL",
		time.Now(), time.Now(), taskID, memberID)

	res, err := s.db.Exec("INSERT INTO time_entries (task_id, member_id, started_at) VALUES (?,?,?)", taskID, memberID, time.Now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	var te models.TimeEntry
	s.db.QueryRow("SELECT id, task_id, member_id, started_at, ended_at, duration, note FROM time_entries WHERE id = ?", id).
		Scan(&te.ID, &te.TaskID, &te.MemberID, &te.StartedAt, &te.EndedAt, &te.Duration, &te.Note)
	return &te, nil
}

func (s *Store) StopTimer(taskID, memberID int64) (*models.TimeEntry, error) {
	now := time.Now()
	var te models.TimeEntry
	err := s.db.QueryRow("SELECT id, task_id, member_id, started_at, ended_at, duration, note FROM time_entries WHERE task_id = ? AND member_id = ? AND ended_at IS NULL ORDER BY started_at DESC LIMIT 1", taskID, memberID).
		Scan(&te.ID, &te.TaskID, &te.MemberID, &te.StartedAt, &te.EndedAt, &te.Duration, &te.Note)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no running timer for this task")
		}
		return nil, err
	}

	duration := int(now.Sub(te.StartedAt).Minutes())
	_, err = s.db.Exec("UPDATE time_entries SET ended_at = ?, duration = ? WHERE id = ?", now, duration, te.ID)
	if err != nil {
		return nil, err
	}

	te.EndedAt = &now
	te.Duration = duration
	return &te, nil
}

func (s *Store) LogTime(taskID, memberID int64, duration int, note string) error {
	now := time.Now()
	_, err := s.db.Exec("INSERT INTO time_entries (task_id, member_id, started_at, ended_at, duration, note) VALUES (?,?,?,?,?,?)",
		taskID, memberID, now, now, duration, note)
	return err
}

func (s *Store) TotalTimeForTask(taskID int64) int {
	var total sql.NullInt64
	s.db.QueryRow("SELECT SUM(duration) FROM time_entries WHERE task_id = ? AND ended_at IS NOT NULL", taskID).Scan(&total)
	if total.Valid {
		return int(total.Int64)
	}
	return 0
}

// ─── Performance Metrics ────────────────────────────────

type MemberPerformance struct {
	Member         models.TeamMember
	TasksDone      int
	TasksOnTime    int
	TasksLate      int
	TasksOpen      int
	FollowupsTotal int
	AvgDaysToClose float64
	Score          float64 // 0-100
}

func (s *Store) MemberPerformance(projectID int64, memberName string) (*MemberPerformance, error) {
	member, err := s.GetTeamMemberByName(projectID, memberName)
	if err != nil {
		return nil, err
	}

	perf := &MemberPerformance{Member: *member}

	// Use Discord ID for task queries
	key := member.DiscordID
	if key == "" {
		key = memberName
	}

	// Tasks done
	s.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE project_id = ? AND assignee = ? AND status = 'done'",
		projectID, key).Scan(&perf.TasksDone)

	// Tasks open
	s.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE project_id = ? AND assignee = ? AND status != 'done'",
		projectID, key).Scan(&perf.TasksOpen)

	// Tasks on time vs late (based on due_date)
	s.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE project_id = ? AND assignee = ? AND status = 'done' AND due_date != '' AND updated_at <= due_date",
		projectID, key).Scan(&perf.TasksOnTime)
	s.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE project_id = ? AND assignee = ? AND status = 'done' AND due_date != '' AND updated_at > due_date",
		projectID, key).Scan(&perf.TasksLate)

	// Follow-ups received
	s.db.QueryRow("SELECT COUNT(*) FROM messages WHERE project_id = ? AND member_id = ? AND msg_type IN ('reminder','followup','escalation')",
		projectID, member.ID).Scan(&perf.FollowupsTotal)

	// Avg days to close
	s.db.QueryRow("SELECT COALESCE(AVG(julianday(updated_at) - julianday(assigned_at)), 0) FROM tasks WHERE project_id = ? AND assignee = ? AND status = 'done' AND assigned_at IS NOT NULL",
		projectID, key).Scan(&perf.AvgDaysToClose)

	// Score: 100 base, -10 per late, -5 per followup, +5 per on-time
	perf.Score = 100.0
	perf.Score += float64(perf.TasksOnTime) * 5
	perf.Score -= float64(perf.TasksLate) * 10
	perf.Score -= float64(perf.FollowupsTotal) * 3
	if perf.Score < 0 {
		perf.Score = 0
	}
	if perf.Score > 100 {
		perf.Score = 100
	}

	return perf, nil
}

func (s *Store) TeamPerformance(projectID int64) ([]MemberPerformance, error) {
	members, err := s.ListTeamMembers(projectID)
	if err != nil {
		return nil, err
	}
	var out []MemberPerformance
	for _, m := range members {
		perf, err := s.MemberPerformance(projectID, m.Name)
		if err != nil {
			continue
		}
		out = append(out, *perf)
	}
	return out, nil
}

// OverdueTasks returns tasks past their due date that aren't done
func (s *Store) OverdueTasks(projectID int64) ([]models.Task, error) {
	today := time.Now().Format("2006-01-02")
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE project_id = ? AND due_date != '' AND due_date < ? AND status != 'done' ORDER BY due_date",
		projectID, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

// TasksDueSoon returns tasks due within N days that aren't done
func (s *Store) TasksDueSoon(projectID int64, withinDays int) ([]models.Task, error) {
	today := time.Now().Format("2006-01-02")
	future := time.Now().AddDate(0, 0, withinDays).Format("2006-01-02")
	rows, err := s.db.Query("SELECT "+taskCols+" FROM tasks WHERE project_id = ? AND due_date != '' AND due_date >= ? AND due_date <= ? AND status != 'done' ORDER BY due_date",
		projectID, today, future)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

// ─── Workload ───────────────────────────────────────────

type MemberWorkload struct {
	Member       models.TeamMember
	OpenTasks    int
	TotalPoints  int
	HoursPerWeek int
	LoadScore    float64 // points per weekly hour
}

func (s *Store) TeamWorkload(projectID int64) ([]MemberWorkload, error) {
	members, err := s.ListTeamMembers(projectID)
	if err != nil {
		return nil, err
	}

	var out []MemberWorkload
	for _, m := range members {
		key := m.DiscordID
		if key == "" {
			key = m.Name
		}
		tasks, _ := s.TasksByAssignee(projectID, key)
		pts := 0
		for _, t := range tasks {
			pts += t.Estimate
		}

		hoursPerWeek := 40
		if sched, err := s.GetSchedule(m.ID); err == nil && sched != nil {
			hoursPerWeek = sched.HoursPerWeek
		}

		// Capacity = hoursPerWeek / 2 (assume ~2h per story point)
		// Load 1.0 = at capacity, >1.5 = overloaded
		capacity := float64(hoursPerWeek) / 2.0
		load := 0.0
		if capacity > 0 {
			load = float64(pts) / capacity
		}

		out = append(out, MemberWorkload{
			Member:       m,
			OpenTasks:    len(tasks),
			TotalPoints:  pts,
			HoursPerWeek: hoursPerWeek,
			LoadScore:    load,
		})
	}
	return out, nil
}
