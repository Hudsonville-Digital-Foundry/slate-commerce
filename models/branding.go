package models

import (
	"time"

	"go.laravel.com/db"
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

	ID      int64
	StoreID int64
	LogoID  *int64
	// LogoPNGID is the logo as a PNG, because many mail apps show no other kind.
	// It is nil when the logo is one already.
	LogoPNGID     *int64 `db:"logo_png_id"`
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

// How tall the logo in an email is.
const (
	LogoSmall  = "small"
	LogoMedium = "medium"
	LogoLarge  = "large"
)

// The emails that staff can put words of their own in.
const (
	EmailOrderConfirmed = "order_confirmed"
	EmailOrderSent      = "order_sent"
	EmailOrderRefunded  = "order_refunded"
)

// EmailText is what a store says in one of its emails, on top of what Slate does.
type EmailText struct {
	// Heading takes the place of Slate's own, unless it is empty.
	Heading string `json:"heading"`
	Message string `json:"message"`
}

// EmailDesign is how a store's emails look, apart from its Branding. It has a row
// for each store that changed that.
type EmailDesign struct {
	model.Model

	ID      int64
	StoreID int64
	// LogoID is a logo for emails only, or nil for the one of the Branding.
	LogoID   *int64
	LogoSize string
	// Centered puts the logo in the middle.
	Centered bool
	// Pictures shows products with a picture.
	Pictures bool
	// Footer is at the bottom of every email.
	Footer    string
	Texts     db.JSON[map[string]EmailText]
	CreatedAt time.Time
	UpdatedAt time.Time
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
