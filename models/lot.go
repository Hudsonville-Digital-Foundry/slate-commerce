package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	LotOpen = "open"
	LotSold = "sold"
)

// Lot is many single cards that the store buys or sells together. Its cards
// stay on the shelf, and count as committed until the lot is sold.
type Lot struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Buyer   string `json:"buyer"`
	Note    string `json:"note"`
	// Cost is what the store paid for the cards that came in with the lot.
	Cost int64 `json:"cost"`
	// Percent of the cards' value is what the lot costs, unless it has a Price.
	Percent int64      `json:"percent"`
	Price   *int64     `json:"price"`
	SoldAt  *time.Time `json:"sold_at"`
	// OrderID is the order that it was sold with, or nil for a sale outside of Slate.
	OrderID   *int64    `json:"order_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	Order *Order `json:"order,omitzero" model:"belongs_to"`
}

// LotCard is copies of a card in a lot, from one location.
type LotCard struct {
	model.Model

	ID         int64 `json:"id"`
	LotID      int64 `json:"lot_id"`
	VariantID  int64 `json:"variant_id"`
	LocationID int64 `json:"location_id"`
	// Quantity is how many are in the lot now, and Bought how many came in with
	// it. The rest was added from the store's stock, or taken out into it.
	Quantity int64 `json:"quantity"`
	Bought   int64 `json:"bought"`
	// Value is what one was worth when the lot was sold. Before, it is worth
	// what the market or the store asks.
	Value     *int64    `json:"value"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Variant  *Variant  `json:"variant,omitzero" model:"belongs_to"`
	Location *Location `json:"location,omitzero" model:"belongs_to"`
}
