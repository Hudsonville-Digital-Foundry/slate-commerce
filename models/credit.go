package models

import (
	"time"

	"go.laravel.com/model"
)

// The kinds of entries in a customer's store credit.
const (
	CreditTradeIn     = "trade_in"
	CreditConsignment = "consignment"
	CreditOrder       = "order"
	// CreditReleased is what an order gives back when nobody finished paying for it.
	CreditReleased = "released"
	CreditRefund   = "refund"
	CreditUsed     = "used"
	CreditAdjusted = "adjusted"
	// CreditReward is what a customer got for their points.
	CreditReward = "reward"
)

// PaidWithCredit is the provider of payments that came out of store credit.
const PaidWithCredit = "store_credit"

// CreditEntry is one change to a customer's store credit. Their balance is
// always the sum of their entries.
type CreditEntry struct {
	model.Model

	ID         int64  `json:"id"`
	StoreID    int64  `json:"store_id"`
	CustomerID int64  `json:"-"`
	Amount     int64  `json:"amount"`
	Kind       string `json:"kind"`
	Note       string `json:"note"`
	// Key makes repeating an entry do nothing.
	Key     string `json:"-"`
	OrderID *int64 `json:"order_id"`
	UserID  *int64 `json:"-"`
	// HappenedAt can be long before CreatedAt, for what was recorded without a
	// connection.
	HappenedAt time.Time `json:"happened_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
