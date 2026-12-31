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
	// DiscountFreeItem gives one item. Customers only get it for their points.
	DiscountFreeItem = "free_item"
)

const (
	GoodsProduct    = "product"
	GoodsTag        = "tag"
	GoodsCollection = "collection"
)

// Goods is a product, everything with a tag, or everything in a collection.
type Goods struct {
	// Kind is product, tag, or collection.
	Kind string `json:"kind"`
	// ID is that of the product or the collection.
	ID  int64  `json:"id,omitzero"`
	Tag string `json:"tag,omitzero"`
	// Name is only filled in to show it.
	Name string `json:"name,omitzero"`
}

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
	// AppliesTo is empty for everything. HighestPrice is the most that an item
	// can cost, and MostOff the most that comes off in all, or 0 for no limit.
	AppliesTo    db.JSON[[]Goods] `json:"applies_to" db:",default"`
	HighestPrice int64            `json:"highest_price"`
	MostOff      int64            `json:"most_off"`
	// CustomerID is set for a coupon that only this customer can use, and
	// PointsEntryID is where they paid for it.
	CustomerID    *int64 `json:"-"`
	PointsEntryID *int64 `json:"-"`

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

// Fits reports whether the price of an item is within the discount's limit.
func (d Discount) Fits(price int64) bool { return d.HighestPrice == 0 || price <= d.HighestPrice }

// OfStaff narrows discounts to those that staff made, without the coupons that
// customers got for their points.
func OfStaff(query *model.Builder[Discount]) *model.Builder[Discount] {
	return query.WhereNull("customer_id")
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

// CodesOfStaff are the codes that staff made for a store.
func CodesOfStaff(storeID int64) *model.Builder[DiscountCode] {
	return model.Query[DiscountCode]().WhereRaw("discount_id in (select id from discounts where store_id = ? and customer_id is null)", storeID)
}
