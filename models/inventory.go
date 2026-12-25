package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// The kinds of movements in the stock ledger. Slate doesn't make
// transferred ones by itself yet.
const (
	MovementReserved    = "reserved"
	MovementReleased    = "released"
	MovementSent        = "sent"
	MovementReturned    = "returned"
	MovementSold        = "sold"
	MovementCounted     = "counted"
	MovementAdjusted    = "adjusted"
	MovementReceived    = "received"
	MovementTransferred = "transferred"
)

type Location struct {
	model.Model

	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SellsOnline bool   `json:"sells_online"`
	Position    int    `json:"position"`
	// Address is where parcels leave from, or nil when nobody entered it.
	Address   *db.JSON[Address] `json:"address"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	DeletedAt *time.Time        `json:"-"`
}

// InventoryLevel is the stock of one variant at one location. Committed units
// are on the shelf but promised to an order or in a lot.
type InventoryLevel struct {
	model.Model

	ID         int64     `json:"id"`
	VariantID  int64     `json:"variant_id"`
	LocationID int64     `json:"location_id"`
	OnHand     int64     `json:"on_hand"`
	Committed  int64     `json:"committed"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	Variant  *Variant  `json:"variant,omitzero" model:"belongs_to"`
	Location *Location `json:"location,omitzero" model:"belongs_to"`
}

// LowStock is how many units are left, at all locations together, when a variant
// is called low.
const LowStock = 3

// LowStockNotice is a variant that became low and that staff haven't been told
// about yet.
type LowStockNotice struct {
	model.Model

	ID        int64
	VariantID int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (l InventoryLevel) Available() int64 {
	return l.OnHand - l.Committed
}

// InventoryMovement records one change to a level. Levels are always the sum
// of their movements.
type InventoryMovement struct {
	model.Model

	ID             int64  `json:"id"`
	VariantID      int64  `json:"variant_id"`
	LocationID     int64  `json:"location_id"`
	OnHandDelta    int64  `json:"on_hand_delta"`
	CommittedDelta int64  `json:"committed_delta"`
	Kind           string `json:"kind"`
	// Reason is what a person or another system says about it, or empty.
	Reason        string    `json:"reason"`
	Source        string    `json:"source"`
	Key           string    `json:"key"`
	OrderID       *int64    `json:"order_id"`
	FulfillmentID *int64    `json:"fulfillment_id"`
	RefundID      *int64    `json:"refund_id"`
	UserID        *int64    `json:"user_id"`
	CreatedAt     time.Time `json:"created_at"`

	Variant  *Variant  `json:"variant,omitzero" model:"belongs_to"`
	Location *Location `json:"location,omitzero" model:"belongs_to"`
	Order    *Order    `json:"order,omitzero" model:"belongs_to"`
	User     *User     `json:"user,omitzero" model:"belongs_to"`
}
