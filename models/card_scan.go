package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
)

// CardScan is a card that somebody held in front of a camera and that waits for
// them to check it. It goes away once the card is in stock or in an offer.
type CardScan struct {
	model.Model

	ID      int64 `json:"id"`
	StoreID int64 `json:"-"`
	UserID  int64 `json:"-"`
	// LotID is the lot that the card came in with, or nil.
	LotID *int64 `json:"-"`
	Key   string `json:"key"`
	// Photo is a small copy as a data URL, to compare with the card.
	Photo string `json:"photo"`
	// Card is nil as long as nobody knows which card it is.
	Card   *db.JSON[card.Card]  `json:"card"`
	Others db.JSON[[]card.Card] `json:"others"`
	// Quote is for staff only, like CardVariant.MarketPrice.
	Quote *db.JSON[card.Quote] `json:"-"`
	// Note says what to look at, and Problem why the card can't be added.
	Note    string `json:"note"`
	Problem string `json:"problem"`

	Condition  string `json:"condition"`
	Finish     string `json:"finish"`
	Grader     string `json:"grader"`
	Grade      string `json:"grade"`
	CertNumber string `json:"cert_number"`
	Quantity   int64  `json:"quantity"`
	// Price is what staff typed. Nil keeps the price that the store has, or
	// follows the market.
	Price     *int64    `json:"price"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`
}
