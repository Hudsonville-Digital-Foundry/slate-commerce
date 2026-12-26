package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Report is a question that staff keep, with a way to show its answer. It
// doesn't belong to a store, because it can be about all of them.
type Report struct {
	model.Model

	ID int64 `json:"id"`
	// UserID is who made it, or nil when they left. Others only see it when it
	// is shared.
	UserID      *int64 `json:"user_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Shared      bool   `json:"shared"`
	// Chart is how to show the answer.
	Chart string `json:"chart"`
	// Question is a reports.Question.
	Question db.JSON[json.RawMessage] `json:"question"`
	// TimeZone says when its days start.
	TimeZone  string    `json:"time_zone"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	User *User `json:"-" model:"belongs_to"`
}

// Dashboard shows several reports together.
type Dashboard struct {
	model.Model

	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	Name      string    `json:"name"`
	Shared    bool      `json:"shared"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Tiles []DashboardTile `json:"tiles,omitzero" model:"has_many"`
	User  *User           `json:"-" model:"belongs_to"`
}

// DashboardTile is the place of a report on a dashboard.
type DashboardTile struct {
	model.Model

	ID          int64 `json:"id"`
	DashboardID int64 `json:"-"`
	ReportID    int64 `json:"report_id"`
	Position    int   `json:"position"`
	// Width is in quarters of the page.
	Width     int       `json:"width"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Report *Report `json:"report,omitzero" model:"belongs_to"`
}
