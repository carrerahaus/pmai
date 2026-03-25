package models

import "time"

type Project struct {
	ID          int64
	Name        string
	Description string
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
