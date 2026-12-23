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

// Discount is a code shoppers enter. Value is in hundredths of a percent for
// a percentage, and in the currency's smallest unit for a fixed amount.
type Discount struct {
	model.Model

	ID              int64      `json:"id"`
	Code            string     `json:"code"`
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
}

// ShippingRate is a flat price for delivery. No countries means everywhere.
type ShippingRate struct {
	model.Model

	ID              int64             `json:"id"`
	Name            string            `json:"name"`
	Amount          int64             `json:"amount"`
	Countries       db.JSON[[]string] `json:"countries"`
	MinimumSubtotal int64             `json:"minimum_subtotal"`
	// The rate is for parcels of these weights. No maximum means any weight.
	MinimumWeightGrams int64     `json:"minimum_weight_grams"`
	MaximumWeightGrams *int64    `json:"maximum_weight_grams"`
	Active             bool      `json:"active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// TaxRate is added on top of prices. RatePPM is in millionths, so 6% is 60000.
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
