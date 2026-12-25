package models

import (
	"time"

	"go.laravel.com/model"
)

// RepairGuide is what only staff may read of a guide. The text itself is its
// article, which could be published one day.
type RepairGuide struct {
	model.Model

	ID        int64  `json:"id"`
	ArticleID int64  `json:"-"`
	Device    string `json:"device"`
	Fault     string `json:"fault"`
	// LaborTitle, LaborPrice and LaborMinutes are what the work usually is.
	LaborTitle   string    `json:"labor_title"`
	LaborPrice   int64     `json:"labor_price"`
	LaborMinutes int64     `json:"labor_minutes"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"updated_at"`

	Article *Article          `json:"article,omitzero" model:"belongs_to"`
	Parts   []RepairGuidePart `json:"parts,omitzero" model:"has_many"`
}

type RepairGuidePart struct {
	model.Model

	ID            int64     `json:"id"`
	RepairGuideID int64     `json:"-"`
	VariantID     int64     `json:"variant_id"`
	Quantity      int64     `json:"quantity"`
	Position      int       `json:"-"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}
