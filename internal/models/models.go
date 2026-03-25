package models

import "time"

type Project struct {
	ID          int64
	Name        string
	Description string
	Repo        string // github owner/repo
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
	Labels      string
	Assignee    string
	SprintID    *int64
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
	Role            string
	ResponsePattern string // fast, normal, slow, unresponsive
	CreatedAt       time.Time
}

type Message struct {
	ID             int64
	ProjectID      int64
	TaskID         int64
	MemberID       int64
	MemberName     string // denormalized for display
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
