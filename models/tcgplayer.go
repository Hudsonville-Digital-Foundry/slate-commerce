package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	// TCGplayerReview waits for staff to say what sold.
	TCGplayerReview = "review"
	// TCGplayerReady has changes for TCGplayer, which staff may have downloaded.
	TCGplayerReady = "ready"
	// TCGplayerLive is on TCGplayer.
	TCGplayerLive = "live"
	// TCGplayerDropped was never used.
	TCGplayerDropped = "dropped"
)

// TCGplayerSettings say what a store lists on TCGplayer. A store without a row
// has the defaults.
type TCGplayerSettings struct {
	model.Model

	ID      int64 `json:"-"`
	StoreID int64 `json:"-"`
	// Keep is how many copies stay off TCGplayer, and Most how many go on it, or
	// 0 for no limit.
	Keep int64 `json:"keep"`
	Most int64 `json:"most"`
	// Percent of the store's price is what a card costs there.
	Percent int64 `json:"percent"`
	// MinimumPrice leaves out cards that would cost less there.
	MinimumPrice int64     `json:"minimum_price"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}

func (TCGplayerSettings) TableName() string { return "tcgplayer_settings" }

// TCGplayerFile is a round of reading TCGplayer's file and making one for it. A
// store has at most one that is in review or ready.
type TCGplayerFile struct {
	model.Model

	ID       int64  `json:"id"`
	StoreID  int64  `json:"-"`
	Status   string `json:"status"`
	Filename string `json:"filename"`
	// Header has TCGplayer's columns, in the order it wrote them.
	Header db.JSON[[]string] `json:"-"`
	// Unknown is how many cards on sale there Slate has no match for.
	Unknown int64 `json:"unknown"`
	// Oversold are cards that sold there and weren't in stock anymore.
	Oversold     db.JSON[[]TCGplayerOversold] `json:"oversold"`
	DownloadedAt *time.Time                   `json:"downloaded_at"`
	UserID       *int64                       `json:"-"`
	CreatedAt    time.Time                    `json:"created_at"`
	UpdatedAt    time.Time                    `json:"updated_at"`
}

func (TCGplayerFile) TableName() string { return "tcgplayer_files" }

type TCGplayerOversold struct {
	Title    string `json:"title"`
	Quantity int64  `json:"quantity"`
}

// TCGplayerListing is a variant that TCGplayer has a number for.
type TCGplayerListing struct {
	model.Model

	ID        int64  `json:"id"`
	StoreID   int64  `json:"-"`
	VariantID int64  `json:"variant_id"`
	SKU       string `json:"sku" db:"sku"`
	// Quantity is how many copies should be on sale there, by the last file that
	// went live. Price is nil until it has one.
	Quantity int64  `json:"quantity"`
	Price    *int64 `json:"price"`
	// Seen is how many the file in review has. Missing is how many fewer that is,
	// so they probably sold.
	Seen    *int64 `json:"-"`
	Missing int64  `json:"missing"`
	// Change and NewPrice are in the file for TCGplayer. NewPrice is nil for a
	// listing that isn't in it.
	Change   int64  `json:"change"`
	NewPrice *int64 `json:"new_price"`
	// Row is what TCGplayer's file said, to give it back as it was.
	Row       db.JSON[map[string]string] `json:"-"`
	CreatedAt time.Time                  `json:"-"`
	UpdatedAt time.Time                  `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}

func (TCGplayerListing) TableName() string { return "tcgplayer_listings" }
