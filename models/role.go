package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Role is a set of permissions that someone put together for their staff.
// Package access knows what they mean.
type Role struct {
	model.Model

	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Permissions db.JSON[[]string] `json:"permissions"`
	CreatedAt   time.Time         `json:"-"`
	UpdatedAt   time.Time         `json:"-"`
}
