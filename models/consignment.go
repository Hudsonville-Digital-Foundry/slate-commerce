package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	ConsignmentSale       = "sale"
	ConsignmentReturn     = "return"
	ConsignmentPaid       = "payout"
	ConsignmentCorrection = "adjusted"
)

// Consignment is an agreement to sell things that stay the customer's until
// someone buys them.
type Consignment struct {
	model.Model

	ID         int64  `json:"id"`
	StoreID    int64  `json:"store_id"`
	Key        string `json:"-"`
	Number     string `json:"number"`
	CustomerID int64  `json:"customer_id"`
	LocationID int64  `json:"location_id"`
	UserID     *int64 `json:"-"`
	Currency   string `json:"currency"`
	// WaitingDays is how long after a sale the owner gets their money, so that
	// the buyer can still bring the item back.
	WaitingDays int64 `json:"waiting_days"`
	// EndsAt is when the owner takes back what wasn't sold.
	EndsAt    time.Time `json:"ends_at"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Items    []ConsignmentItem `json:"items,omitzero" model:"has_many"`
	Customer *Customer         `json:"customer,omitzero" model:"belongs_to"`
	Location *Location         `json:"location,omitzero" model:"belongs_to"`
	User     *User             `json:"user,omitzero" model:"belongs_to"`
}

// ConsignmentItem is a listing of its own, so that every sale of its variant is
// known to be the owner's.
type ConsignmentItem struct {
	model.Model

	ID            int64  `json:"id"`
	ConsignmentID int64  `json:"consignment_id"`
	Key           string `json:"key"`
	VariantID     int64  `json:"variant_id"`
	Title         string `json:"title"`
	ProductType   string `json:"product_type"`
	Condition     string `json:"condition"`
	Quantity      int64  `json:"quantity"`
	// Price is what it was first offered for.
	Price int64 `json:"price"`
	// SharePPM is the owner's part of a sale before tax, in millionths.
	SharePPM         int64     `json:"share_ppm" db:"share_ppm"`
	SoldQuantity     int64     `json:"sold_quantity"`
	ReturnedQuantity int64     `json:"returned_quantity"`
	Position         int       `json:"-"`
	CreatedAt        time.Time `json:"-"`
	UpdatedAt        time.Time `json:"-"`

	Consignment *Consignment `json:"consignment,omitzero" model:"belongs_to"`
	Variant     *Variant     `json:"variant,omitzero" model:"belongs_to"`
}

// Left is how many the store still has to sell or give back.
func (i ConsignmentItem) Left() int64 { return i.Quantity - i.SoldQuantity - i.ReturnedQuantity }

// ConsignmentEntry changes what the store owes the owner of consigned items.
// Rows are never updated or deleted.
type ConsignmentEntry struct {
	model.Model

	ID                  int64  `json:"id"`
	StoreID             int64  `json:"store_id"`
	CustomerID          int64  `json:"-"`
	ConsignmentItemID   *int64 `json:"consignment_item_id"`
	OrderID             *int64 `json:"order_id"`
	ConsignmentPayoutID *int64 `json:"consignment_payout_id"`
	UserID              *int64 `json:"-"`
	Kind                string `json:"kind"`
	Quantity            int64  `json:"quantity"`
	Amount              int64  `json:"amount"`
	Note                string `json:"note"`
	Key                 string `json:"-"`
	// PayableAt is when the amount starts to count for a payout.
	PayableAt  time.Time `json:"payable_at"`
	HappenedAt time.Time `json:"happened_at"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

type ConsignmentPayout struct {
	model.Model

	ID         int64     `json:"id"`
	StoreID    int64     `json:"store_id"`
	Key        string    `json:"-"`
	Number     string    `json:"number"`
	CustomerID int64     `json:"-"`
	UserID     *int64    `json:"-"`
	Method     string    `json:"method"`
	Currency   string    `json:"currency"`
	Amount     int64     `json:"amount"`
	Note       string    `json:"note"`
	PaidAt     time.Time `json:"paid_at"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`
}
