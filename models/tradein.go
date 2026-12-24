package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	TradeInOffered  = "offered"
	TradeInAccepted = "accepted"
	TradeInDeclined = "declined"

	PayoutCash   = "cash"
	PayoutCredit = "credit"
	PayoutCheck  = "check"
)

// TradeIn is an offer to buy things from a customer.
type TradeIn struct {
	model.Model

	ID         int64  `json:"id"`
	StoreID    int64  `json:"store_id"`
	Key        string `json:"-"`
	Number     string `json:"number"`
	CustomerID int64  `json:"customer_id"`
	LocationID int64  `json:"location_id"`
	UserID     *int64 `json:"-"`
	Status     string `json:"status"`
	Currency   string `json:"currency"`
	// Payout is how the customer was paid, and Total what they got. Both are
	// empty until they accept.
	Payout string `json:"payout"`
	Total  int64  `json:"total"`
	Note   string `json:"note"`
	// LotID is the lot of singles that its cards went into.
	LotID *int64 `json:"lot_id"`
	// DecidedAt is when the customer accepted or declined.
	DecidedAt *time.Time `json:"decided_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`

	Items    []TradeInItem `json:"items,omitzero" model:"has_many"`
	Customer *Customer     `json:"customer,omitzero" model:"belongs_to"`
	Location *Location     `json:"location,omitzero" model:"belongs_to"`
	Lot      *Lot          `json:"lot,omitzero" model:"belongs_to"`
	User     *User         `json:"user,omitzero" model:"belongs_to"`
}

// TradeInItem is one kind of thing in an offer. Price is what the store wants
// to sell it for, and Cash and Credit are what it pays for one.
type TradeInItem struct {
	model.Model

	ID        int64  `json:"id"`
	TradeInID int64  `json:"-"`
	Key       string `json:"key"`
	// VariantID is empty for something that the store doesn't sell yet. Accepting
	// the offer makes a draft product of it.
	VariantID   *int64    `json:"variant_id"`
	Title       string    `json:"title"`
	ProductType string    `json:"product_type"`
	Condition   string    `json:"condition"`
	Quantity    int64     `json:"quantity"`
	Price       int64     `json:"price"`
	Cash        int64     `json:"cash"`
	Credit      int64     `json:"credit"`
	Position    int       `json:"-"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}

// Paid is what the store pays for one.
func (i TradeInItem) Paid(payout string) int64 {
	if payout == PayoutCredit {
		return i.Credit
	}

	return i.Cash
}

// TradeInRate is what the store pays for some items, in millionths of their
// price. An empty type or condition fits every item. When several rates fit,
// the one that says most about the item counts. The module's settings hold what
// the store pays when none does.
type TradeInRate struct {
	model.Model

	ID          int64  `json:"id"`
	StoreID     int64  `json:"store_id"`
	ProductType string `json:"product_type"`
	Condition   string `json:"condition"`
	// MinimumPrice is what the item has to sell for at least, and MinimumStock
	// how many the store has to have already.
	MinimumPrice int64     `json:"minimum_price"`
	MinimumStock int64     `json:"minimum_stock"`
	CashPPM      int64     `json:"cash_ppm" db:"cash_ppm"`
	CreditPPM    int64     `json:"credit_ppm" db:"credit_ppm"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}
