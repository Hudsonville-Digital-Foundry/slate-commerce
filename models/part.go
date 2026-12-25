package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	PartsOrdered  = "ordered"
	PartsReceived = "received"
	PartsCanceled = "canceled"

	// PartType is the product type of a part that was added as one.
	PartType = "Repair parts"
)

type Supplier struct {
	model.Model

	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Contact is a website, a phone number or whatever else helps to order.
	Contact   string    `json:"contact"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// Part is what the store knows about a variant that it repairs things with.
type Part struct {
	model.Model

	ID          int64  `json:"id"`
	VariantID   int64  `json:"variant_id"`
	SupplierID  *int64 `json:"supplier_id"`
	SupplierSKU string `json:"supplier_sku"`
	// Cost is what the store last paid for one.
	Cost int64 `json:"cost"`
	// ReorderLevel is how few are left when it is time to order more. Nil means
	// that the store only orders it for a repair.
	ReorderLevel    *int64    `json:"reorder_level"`
	ReorderQuantity int64     `json:"reorder_quantity"`
	CreatedAt       time.Time `json:"-"`
	UpdatedAt       time.Time `json:"-"`

	Variant  *Variant  `json:"variant,omitzero" model:"belongs_to"`
	Supplier *Supplier `json:"supplier,omitzero" model:"belongs_to"`
}

// PartOrder is parts that the store bought from a supplier.
type PartOrder struct {
	model.Model

	ID         int64     `json:"id"`
	Key        string    `json:"-"`
	Number     string    `json:"number"`
	SupplierID *int64    `json:"supplier_id"`
	LocationID int64     `json:"location_id"`
	UserID     *int64    `json:"-"`
	Status     string    `json:"status"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	Items    []PartOrderItem `json:"items,omitzero" model:"has_many"`
	Supplier *Supplier       `json:"supplier,omitzero" model:"belongs_to"`
	Location *Location       `json:"location,omitzero" model:"belongs_to"`
	User     *User           `json:"user,omitzero" model:"belongs_to"`
}

type PartOrderItem struct {
	model.Model

	ID               int64     `json:"id"`
	PartOrderID      int64     `json:"-"`
	VariantID        int64     `json:"variant_id"`
	Quantity         int64     `json:"quantity"`
	ReceivedQuantity int64     `json:"received_quantity"`
	Cost             int64     `json:"cost"`
	CreatedAt        time.Time `json:"-"`
	UpdatedAt        time.Time `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}

// RepairStock is what a repair took from the stock of one location. Held units
// are on the shelf but promised to it, and used ones are gone.
type RepairStock struct {
	model.Model

	ID         int64
	RepairID   int64
	VariantID  int64
	LocationID int64
	Held       int64
	Used       int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
