package store

import (
	"database/sql"
	"time"

	"github.com/carrerahaus/pmai/internal/models"
)

func (s *Store) CreateCheckIn(projectID int64, title string, scheduledAt time.Time, duration int, attendees, agenda, reason string) (*models.CheckIn, error) {
	res, err := s.db.Exec(
		"INSERT INTO checkins (project_id, title, scheduled_at, duration, attendees, agenda, reason) VALUES (?,?,?,?,?,?,?)",
		projectID, title, scheduledAt, duration, attendees, agenda, reason)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetCheckIn(id)
}

func (s *Store) GetCheckIn(id int64) (*models.CheckIn, error) {
	var c models.CheckIn
	err := s.db.QueryRow("SELECT id, project_id, title, scheduled_at, duration, attendees, agenda, status, reason, notes, created_at FROM checkins WHERE id = ?", id).
		Scan(&c.ID, &c.ProjectID, &c.Title, &c.ScheduledAt, &c.Duration, &c.Attendees, &c.Agenda, &c.Status, &c.Reason, &c.Notes, &c.CreatedAt)
	return &c, err
}

func (s *Store) ListCheckIns(projectID int64, status string) ([]models.CheckIn, error) {
	query := "SELECT id, project_id, title, scheduled_at, duration, attendees, agenda, status, reason, notes, created_at FROM checkins WHERE project_id = ?"
	args := []any{projectID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	query += " ORDER BY scheduled_at DESC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.CheckIn
	for rows.Next() {
		var c models.CheckIn
		rows.Scan(&c.ID, &c.ProjectID, &c.Title, &c.ScheduledAt, &c.Duration, &c.Attendees, &c.Agenda, &c.Status, &c.Reason, &c.Notes, &c.CreatedAt)
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) UpcomingCheckIn(projectID int64) (*models.CheckIn, error) {
	var c models.CheckIn
	err := s.db.QueryRow("SELECT id, project_id, title, scheduled_at, duration, attendees, agenda, status, reason, notes, created_at FROM checkins WHERE project_id = ? AND status = 'scheduled' AND scheduled_at > ? ORDER BY scheduled_at LIMIT 1",
		projectID, time.Now()).
		Scan(&c.ID, &c.ProjectID, &c.Title, &c.ScheduledAt, &c.Duration, &c.Attendees, &c.Agenda, &c.Status, &c.Reason, &c.Notes, &c.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &c, err
}

func (s *Store) CompleteCheckIn(id int64, notes string) error {
	_, err := s.db.Exec("UPDATE checkins SET status = 'completed', notes = ? WHERE id = ?", notes, id)
	return err
}

func (s *Store) CancelCheckIn(id int64) error {
	_, err := s.db.Exec("UPDATE checkins SET status = 'cancelled' WHERE id = ?", id)
	return err
}
