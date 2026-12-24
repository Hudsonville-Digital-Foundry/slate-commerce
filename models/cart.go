package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Cart struct {
	model.Model

	ID           int64  `json:"-"`
	Token        string `json:"token"`
	DiscountCode string `json:"discount_code"`
	// CustomerID is set when the shopper is signed in.
	CustomerID *int64    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	Items []CartItem `json:"items,omitzero" model:"has_many"`
}

type CartItem struct {
	model.Model

	ID         int64               `json:"id"`
	CartID     int64               `json:"-"`
	VariantID  int64               `json:"variant_id"`
	Quantity   int64               `json:"quantity"`
	Properties db.JSON[Properties] `json:"properties"`
	CreatedAt  time.Time           `json:"-"`
	UpdatedAt  time.Time           `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}
