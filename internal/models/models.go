package models

import "time"

type Project struct {
	ID          int64
	Name        string
	Description string
	Repo        string
	Status      string // active, archived
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Task struct {
	ID          int64
	ProjectID   int64
	Title       string
	Description string
	Status      string // backlog, todo, in_progress, review, done
	Priority    string // low, medium, high, critical
	Complexity  string // simple, moderate, complex, expert
	Estimate    int    // story points
	Labels      string
	Assignee    string
	SprintID    *int64
	DueDate     string
	CompletionCriteria string
	AssignedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Sprint struct {
	ID        int64
	ProjectID int64
	Name      string
	Goal      string
	StartDate string
	EndDate   string
	Status    string // planning, active, completed
	CreatedAt time.Time
}

type TeamMember struct {
	ID              int64
	ProjectID       int64
	Name            string
	Email           string
	GithubHandle    string
	DiscordID       string
	Role            string
	SkillLevel      string // junior, mid, senior, lead
	ResponsePattern string // fast, normal, slow, unresponsive
	CreatedAt       time.Time
}

type MemberSchedule struct {
	ID           int64
	MemberID     int64
	Timezone     string // e.g. "America/Mexico_City"
	WorkStart    string // "09:00"
	WorkEnd      string // "18:00"
	WorkDays     string // "mon,tue,wed,thu,fri"
	HoursPerWeek int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type DayOff struct {
	ID       int64
	MemberID int64
	Date     string // "2026-04-01"
	Reason   string
}

type Message struct {
	ID             int64
	ProjectID      int64
	TaskID         int64
	MemberID       int64
	MemberName     string
	Content        string
	MsgType        string // assignment, reminder, followup, escalation, info
	Attempt        int
	SentAt         time.Time
	AcknowledgedAt *time.Time
}

type GitCommit struct {
	ID        int64
	ProjectID int64
	SHA       string
	Author    string
	Message   string
	Timestamp time.Time
	SyncedAt  time.Time
}

type CheckIn struct {
	ID          int64
	ProjectID   int64
	Title       string
	ScheduledAt time.Time
	Duration    int    // minutes
	Attendees   string // comma-separated
	Agenda      string
	Status      string // scheduled, completed, cancelled
	Reason      string // AI reasoning
	Notes       string
	CreatedAt   time.Time
}

type TaskDependency struct {
	ID              int64
	TaskID          int64
	DependsOnTaskID int64
	DepType         string // blocks, relates_to
}

type Decision struct {
	ID        int64
	ProjectID int64
	Title     string
	Context   string
	Decision  string
	DecidedBy string
	DecidedAt time.Time
}

type Milestone struct {
	ID          int64
	ProjectID   int64
	Title       string
	Description string
	TargetDate  string
	Status      string // active, completed
	CompletedAt *time.Time
	CreatedAt   time.Time
}

type Risk struct {
	ID         int64
	ProjectID  int64
	Title      string
	Impact     string // low, medium, high, critical
	Likelihood string // low, medium, high
	Status     string // open, mitigated, resolved
	Mitigation string
	Owner      string
	CreatedAt  time.Time
	ResolvedAt *time.Time
}

type TimeEntry struct {
	ID        int64
	TaskID    int64
	MemberID  int64
	StartedAt time.Time
	EndedAt   *time.Time
	Duration  int // minutes
	Note      string
}
