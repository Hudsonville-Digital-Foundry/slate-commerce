package models

import (
	"time"

	"go.laravel.com/model"
)

// Redirect sends visitors of an address that doesn't exist anymore to
// another one.
type Redirect struct {
	model.Model

	ID int64 `json:"id"`
	// Path is in lower case. A part that is * stands for any text.
	Path      string    `json:"path"`
	Target    string    `json:"target"`
	Parts     int       `json:"-"`
	Wildcards int       `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`
}
