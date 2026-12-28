package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	DiscountPercentage   = "percentage"
	DiscountFixedAmount  = "fixed_amount"
	DiscountFreeShipping = "free_shipping"
)

// Discount applies to a cart when a shopper enters one of its codes. Value is in hundredths of a percent for
// a percentage, and in the currency's smallest unit for a fixed amount.
type Discount struct {
	model.Model

	ID              int64      `json:"id"`
	StoreID         int64      `json:"store_id" db:",default"`
	Title           string     `json:"title"`
	Kind            string     `json:"kind"`
	Value           int64      `json:"value"`
	MinimumSubtotal int64      `json:"minimum_subtotal"`
	UsageLimit      *int       `json:"usage_limit"`
	UsedCount       int        `json:"used_count"`
	Active          bool       `json:"active"`
	StartsAt        *time.Time `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	Codes []DiscountCode `json:"codes,omitzero" model:"has_many"`
}

// Runs reports whether a discount is on at a moment.
func (d Discount) Runs(at time.Time) bool {
	return d.Active && (d.StartsAt == nil || !at.Before(*d.StartsAt)) && (d.EndsAt == nil || at.Before(*d.EndsAt))
}

// UsedUp reports whether a discount reached its limit.
func (d Discount) UsedUp() bool {
	return d.UsageLimit != nil && d.UsedCount >= *d.UsageLimit
}

type DiscountCode struct {
	model.Model

	ID         int64     `json:"id"`
	DiscountID int64     `json:"-"`
	Code       string    `json:"code"`
	UsedCount  int       `json:"used_count"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`

	Discount *Discount `json:"-" model:"belongs_to"`
}

// ShippingRate is a flat price for delivery. No countries means everywhere, and
// no regions means the whole country, apart from the excluded ones.
type ShippingRate struct {
	model.Model

	ID              int64             `json:"id"`
	StoreID         int64             `json:"store_id" db:",default"`
	Name            string            `json:"name"`
	Amount          int64             `json:"amount"`
	Countries       db.JSON[[]string] `json:"countries"`
	Regions         db.JSON[[]string] `json:"regions" db:",default"`
	ExcludedRegions db.JSON[[]string] `json:"excluded_regions" db:",default"`
	MinimumSubtotal int64             `json:"minimum_subtotal"`
	// The rate is for parcels of these weights. No maximum means any weight.
	MinimumWeightGrams int64     `json:"minimum_weight_grams"`
	MaximumWeightGrams *int64    `json:"maximum_weight_grams"`
	Active             bool      `json:"active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Suits says whether the rate is for an order of this price and weight.
func (r ShippingRate) Suits(subtotal, grams int64) bool {
	return subtotal >= r.MinimumSubtotal && grams >= r.MinimumWeightGrams &&
		(r.MaximumWeightGrams == nil || grams <= *r.MaximumWeightGrams)
}

// TaxRate is added on top of prices, or worked out from prices that include it. RatePPM is in millionths, so 6% is 60000.
type TaxRate struct {
	model.Model

	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	Country           string    `json:"country"`
	Region            string    `json:"region"`
	RatePPM           int64     `json:"rate_ppm" db:"rate_ppm"`
	AppliesToShipping bool      `json:"applies_to_shipping"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
