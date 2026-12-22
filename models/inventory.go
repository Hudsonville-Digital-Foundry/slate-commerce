package models

import (
	"time"

	"go.laravel.com/model"
)

type Location struct {
	model.Model

	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	SellsOnline bool      `json:"sells_online"`
	Position    int       `json:"position"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// InventoryLevel is the stock of one variant at one location. Committed units
// are on the shelf but promised to an order.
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

func (l InventoryLevel) Available() int64 {
	return l.OnHand - l.Committed
}

// InventoryMovement records one change to a level. Levels are always the sum
// of their movements.
type InventoryMovement struct {
	model.Model

	ID             int64     `json:"id"`
	VariantID      int64     `json:"variant_id"`
	LocationID     int64     `json:"location_id"`
	OnHandDelta    int64     `json:"on_hand_delta"`
	CommittedDelta int64     `json:"committed_delta"`
	Reason         string    `json:"reason"`
	Source         string    `json:"source"`
	Key            string    `json:"key"`
	CreatedAt      time.Time `json:"created_at"`

	Variant  *Variant  `json:"variant,omitzero" model:"belongs_to"`
	Location *Location `json:"location,omitzero" model:"belongs_to"`
}
