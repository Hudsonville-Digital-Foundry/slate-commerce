package models

import (
	"time"

	"go.laravel.com/model"
)

// Redirect sends visitors of an address that doesn't exist anymore to
// another one.
type Redirect struct {
	model.Model

	ID      int64 `json:"id"`
	StoreID int64 `json:"-" db:",default"`
	// Path is in lower case. A part that is * stands for any text. Those of
	// other stores than the first have the store in front, because no two
	// redirects may have the same path.
	Path      string    `json:"path"`
	Target    string    `json:"target"`
	Parts     int       `json:"-"`
	Wildcards int       `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`
}
