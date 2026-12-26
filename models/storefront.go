package models

import (
	"time"

	"go.laravel.com/model"
)

// When shoppers see how many units of a variant are left.
const (
	StockCountsNever  = "never"
	StockCountsLow    = "low"
	StockCountsAlways = "always"
)

// StorefrontSettings has a row for each store that changed them.
type StorefrontSettings struct {
	model.Model

	ID          int64  `json:"-"`
	StoreID     int64  `json:"-"`
	StockCounts string `json:"stock_counts"`
	// LowStock is the most units that StockCountsLow shows.
	LowStock int64 `json:"low_stock"`
	// PricesIncludeTax says that the tax is already in every price of the store,
	// also those for delivery, instead of being added at checkout.
	PricesIncludeTax bool      `json:"prices_include_tax"`
	CreatedAt        time.Time `json:"-"`
	UpdatedAt        time.Time `json:"-"`
}

// UnitsLeft is what shoppers may know about a stock of left units, or nil.
func (s StorefrontSettings) UnitsLeft(left int64) *int64 {
	left = max(left, 0)
	if s.StockCounts == StockCountsAlways || s.StockCounts == StockCountsLow && left <= s.LowStock {
		return &left
	}

	return nil
}
