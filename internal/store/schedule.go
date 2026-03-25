package store

import (
	"database/sql"
	"strings"
	"time"

	"github.com/carrerahaus/pmai/internal/models"
)

func (s *Store) SetSchedule(memberID int64, timezone, workStart, workEnd, workDays string, hoursPerWeek int) error {
	_, err := s.db.Exec(`
		INSERT INTO member_schedules (member_id, timezone, work_start, work_end, work_days, hours_per_week)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(member_id) DO UPDATE SET
			timezone=excluded.timezone, work_start=excluded.work_start, work_end=excluded.work_end,
			work_days=excluded.work_days, hours_per_week=excluded.hours_per_week, updated_at=CURRENT_TIMESTAMP`,
		memberID, timezone, workStart, workEnd, workDays, hoursPerWeek)
	return err
}

func (s *Store) GetSchedule(memberID int64) (*models.MemberSchedule, error) {
	var ms models.MemberSchedule
	err := s.db.QueryRow("SELECT id, member_id, timezone, work_start, work_end, work_days, hours_per_week, created_at, updated_at FROM member_schedules WHERE member_id = ?", memberID).
		Scan(&ms.ID, &ms.MemberID, &ms.Timezone, &ms.WorkStart, &ms.WorkEnd, &ms.WorkDays, &ms.HoursPerWeek, &ms.CreatedAt, &ms.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &ms, err
}

func (s *Store) AddDayOff(memberID int64, date, reason string) error {
	_, err := s.db.Exec("INSERT INTO days_off (member_id, date, reason) VALUES (?, ?, ?)", memberID, date, reason)
	return err
}

func (s *Store) ListDaysOff(memberID int64) ([]models.DayOff, error) {
	rows, err := s.db.Query("SELECT id, member_id, date, reason FROM days_off WHERE member_id = ? ORDER BY date", memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.DayOff
	for rows.Next() {
		var d models.DayOff
		rows.Scan(&d.ID, &d.MemberID, &d.Date, &d.Reason)
		out = append(out, d)
	}
	return out, nil
}

func (s *Store) RemoveDayOff(id int64) error {
	_, err := s.db.Exec("DELETE FROM days_off WHERE id = ?", id)
	return err
}

// IsAvailable checks if a member is available at a given time
type MemberScheduleInfo struct {
	Timezone  string
	WorkStart string
	WorkEnd   string
	WorkDays  string
	Hours     int
}

func (s *Store) IsAvailable(memberID int64, at time.Time) bool {
	sched, err := s.GetSchedule(memberID)
	if err != nil || sched == nil {
		return true // assume available if no schedule set
	}

	// Check timezone
	loc, err := time.LoadLocation(sched.Timezone)
	if err != nil {
		loc = time.UTC
	}
	localTime := at.In(loc)

	// Check work day
	dayName := strings.ToLower(localTime.Weekday().String()[:3])
	workDays := strings.Split(strings.ToLower(sched.WorkDays), ",")
	isWorkDay := false
	for _, d := range workDays {
		if strings.TrimSpace(d) == dayName {
			isWorkDay = true
			break
		}
	}
	if !isWorkDay {
		return false
	}

	// Check day off
	dateStr := localTime.Format("2006-01-02")
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM days_off WHERE member_id = ? AND date = ?", memberID, dateStr).Scan(&count)
	if count > 0 {
		return false
	}

	// Check work hours
	currentTime := localTime.Format("15:04")
	if currentTime < sched.WorkStart || currentTime >= sched.WorkEnd {
		return false
	}

	return true
}

// WorkingHoursSince calculates how many working hours have elapsed since a given time
func (s *Store) WorkingHoursSince(memberID int64, since time.Time) float64 {
	sched, err := s.GetSchedule(memberID)
	if err != nil || sched == nil {
		// No schedule: count all hours
		return time.Since(since).Hours()
	}

	loc, err := time.LoadLocation(sched.Timezone)
	if err != nil {
		loc = time.UTC
	}

	workDays := strings.Split(strings.ToLower(sched.WorkDays), ",")
	workDaySet := make(map[string]bool)
	for _, d := range workDays {
		workDaySet[strings.TrimSpace(d)] = true
	}

	// Parse work hours
	startH, startM := parseTime(sched.WorkStart)
	endH, endM := parseTime(sched.WorkEnd)
	dailyHours := float64(endH-startH) + float64(endM-startM)/60.0

	// Count working days between since and now
	now := time.Now()
	total := 0.0
	current := since.In(loc)
	end := now.In(loc)

	for current.Before(end) {
		dayName := strings.ToLower(current.Weekday().String()[:3])
		if workDaySet[dayName] {
			dateStr := current.Format("2006-01-02")
			var count int
			s.db.QueryRow("SELECT COUNT(*) FROM days_off WHERE member_id = ? AND date = ?", memberID, dateStr).Scan(&count)
			if count == 0 {
				total += dailyHours
			}
		}
		current = current.AddDate(0, 0, 1)
		current = time.Date(current.Year(), current.Month(), current.Day(), 0, 0, 0, 0, loc)
	}

	return total
}

func parseTime(t string) (int, int) {
	var h, m int
	parts := strings.Split(t, ":")
	if len(parts) >= 1 {
		fmt_Sscanf(parts[0], &h)
	}
	if len(parts) >= 2 {
		fmt_Sscanf(parts[1], &m)
	}
	return h, m
}

func fmt_Sscanf(s string, v *int) {
	for _, c := range s {
		if c >= '0' && c <= '9' {
			*v = *v*10 + int(c-'0')
		}
	}
}

// FindOverlappingSlot finds a time when all given members are available
func (s *Store) FindOverlappingSlot(memberIDs []int64, afterTime time.Time, durationMinutes int) (time.Time, error) {
	// Try each 30-minute slot in the next 7 days
	candidate := afterTime.Truncate(30 * time.Minute).Add(30 * time.Minute)
	end := afterTime.AddDate(0, 0, 7)

	for candidate.Before(end) {
		allAvailable := true
		for _, mid := range memberIDs {
			if !s.IsAvailable(mid, candidate) {
				allAvailable = false
				break
			}
		}
		if allAvailable {
			return candidate, nil
		}
		candidate = candidate.Add(30 * time.Minute)
	}

	// Fallback: return next business day 10am UTC
	next := afterTime.AddDate(0, 0, 1)
	return time.Date(next.Year(), next.Month(), next.Day(), 10, 0, 0, 0, time.UTC), nil
}
