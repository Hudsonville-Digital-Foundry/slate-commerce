package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Cart struct {
	model.Model

	ID           int64  `json:"-"`
	StoreID      int64  `json:"-" db:",default"`
	Token        string `json:"token"`
	DiscountCode string `json:"discount_code"`
	// CustomerID is set when the shopper is signed in.
	CustomerID *int64 `json:"-"`
	// Email is who left the cart, as far as they said so at checkout.
	Email string `json:"-"`
	// AcceptsMarketing says that this shopper agreed to marketing emails.
	AcceptsMarketing bool      `json:"-"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	Items []CartItem `json:"items,omitzero" model:"has_many"`
}

type CartItem struct {
	model.Model

	ID         int64               `json:"id"`
	CartID     int64               `json:"-"`
	VariantID  int64               `json:"variant_id"`
	Quantity   int64               `json:"quantity"`
	Properties db.JSON[Properties] `json:"properties"`
	// SubscriptionPlanID is set when the shopper wants this again and again.
	SubscriptionPlanID *int64    `json:"-"`
	CreatedAt          time.Time `json:"-"`
	UpdatedAt          time.Time `json:"-"`

	Variant *Variant `json:"variant,omitzero" model:"belongs_to"`
}
