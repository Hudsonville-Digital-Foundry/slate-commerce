package models

import (
	"time"

	"go.laravel.com/model"
)

// What the corners of buttons, fields, and boxes look like.
const (
	CornersSquare = "square"
	CornersSoft   = "soft"
	CornersRound  = "round"
)

// Branding is how the pages that Slate hosts for a store's customers look. It has
// a row for each store that changed that. An empty color is Slate's own.
type Branding struct {
	model.Model

	ID            int64
	StoreID       int64
	LogoID        *int64
	IconID        *int64
	HeadingFontID *int64
	BodyFontID    *int64
	PageColor     string
	TextColor     string
	ButtonColor   string
	HeaderColor   string
	Corners       string
	// CreditsSlate shows "Runs on Slate" at the bottom.
	CreditsSlate bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// The kinds of a BrandFile.
const (
	BrandImage = "image"
	BrandFont  = "font"
)

// BrandFile is a logo, an icon, or a font of a store. These are few and small, so
// they are in the database, where every server and backup has them. Fonts also
// have to come from the store's own address, and those in a bucket don't.
type BrandFile struct {
	model.Model

	ID      int64
	StoreID int64
	// Name is made from the contents, so it never means another file.
	Name string
	Kind string
	// Variable says that a font has every weight, instead of a single one.
	Variable  bool
	Contents  []byte
	CreatedAt time.Time
	UpdatedAt time.Time
}
