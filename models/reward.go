package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// The kinds of entries in a customer's points.
const (
	// PointsOrder is what an order earned, or lost again after a refund.
	PointsOrder    = "order"
	PointsRedeemed = "redeemed"
	PointsAdjusted = "adjusted"
)

// RewardProgram says how customers earn points. There is none until staff save
// it for the first time.
type RewardProgram struct {
	model.Model

	ID int64 `json:"-"`
	// RateMilli is how many thousandths of a point one dollar earns, or one
	// whole unit of the store's currency.
	RateMilli int64 `json:"rate_milli"`
	// StartsAt is when the first orders that earn points were placed.
	StartsAt time.Time `json:"starts_at"`
	// SkippedConnections are synced systems whose orders earn nothing.
	SkippedConnections db.JSON[[]int64] `json:"skipped_connections"`
	CreatedAt          time.Time        `json:"-"`
	UpdatedAt          time.Time        `json:"-"`
}

// Reward is something that customers get for their points.
type Reward struct {
	model.Model

	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Points int64  `json:"points"`
	// Amount is what the reward is worth in money, or 0 for something that
	// staff hand over.
	Amount    int64     `json:"amount"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// PointsEntry is one change to a customer's points. Their balance is always the
// sum of their entries.
type PointsEntry struct {
	model.Model

	ID         int64  `json:"id"`
	CustomerID int64  `json:"-"`
	Points     int64  `json:"points"`
	Kind       string `json:"kind"`
	Note       string `json:"note"`
	// Key makes repeating an entry do nothing.
	Key        string    `json:"-"`
	OrderID    *int64    `json:"order_id"`
	RewardID   *int64    `json:"-"`
	UserID     *int64    `json:"-"`
	HappenedAt time.Time `json:"happened_at"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

// RewardOrder remembers what an order earns by, so that a refund takes back
// what was given, whatever the program says by then.
type RewardOrder struct {
	model.Model

	ID        int64
	OrderID   int64
	RateMilli int64
	// SeenAt is the order's updated_at when its points were last worked out.
	SeenAt    time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}
