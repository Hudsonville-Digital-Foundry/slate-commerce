// Package shipping is the contract between Slate and the modules that quote
// delivery prices, such as a carrier's live rates.
package shipping

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type Provider interface {
	// Rates quotes the ways to deliver a parcel. No rates means that this
	// provider doesn't deliver there, which isn't an error.
	Rates(ctx context.Context, parcel Parcel) ([]Rate, error)
}

type Parcel struct {
	Address  models.Address
	Currency string
	// Subtotal is the price of everything in the parcel, after discounts.
	Subtotal int64
	Items    []Item
}

type Item struct {
	VariantID int64
	SKU       string
	Quantity  int64
	// WeightGrams is the weight of one unit. Zero means that nobody entered it.
	WeightGrams int64
}

type Rate struct {
	// ID is what the shopper's choice is remembered by. It must stay the same
	// from one quote to the next.
	ID     string `json:"id"`
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}
