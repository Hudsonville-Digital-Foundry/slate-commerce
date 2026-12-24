package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Company is a business account. Everyone who buys for it gets its prices.
type Company struct {
	model.Model

	ID   int64  `json:"id"`
	Name string `json:"name"`
	// PriceListID is nil for a company that pays what everyone pays.
	PriceListID *int64 `json:"price_list_id"`
	TaxExempt   bool   `json:"tax_exempt"`
	// TaxCertificate is the number of the certificate that the exemption rests on.
	TaxCertificate string `json:"tax_certificate"`
	// PaymentDays is how long they have to pay after they order. With 0 they pay
	// at the checkout.
	PaymentDays int       `json:"payment_days"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	PriceList *PriceList `json:"price_list,omitzero" model:"belongs_to"`
	Customers []Customer `json:"customers,omitzero" model:"has_many"`
}

// PriceList is what some buyers pay instead of the usual prices.
type PriceList struct {
	model.Model

	ID   int64  `json:"id"`
	Name string `json:"name"`
	// BasedOnID is the list that this one changes, or nil when it changes the
	// usual prices. That list isn't based on another one.
	BasedOnID *int64 `json:"based_on_id"`
	// PercentOff is in hundredths of a percent. It comes off every price that the
	// list doesn't set itself.
	PercentOff int64 `json:"percent_off"`
	// MinimumOrder is the least that the items of an order have to come to.
	MinimumOrder int64 `json:"minimum_order"`
	// AllowsDiscounts says that discount codes come off these prices too.
	AllowsDiscounts bool      `json:"allows_discounts"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	BasedOn *PriceList `json:"based_on,omitzero" model:"belongs_to"`
}

// PriceListPrice is the price of one unit when buying at least Quantity.
type PriceListPrice struct {
	model.Model

	ID          int64     `json:"-"`
	PriceListID int64     `json:"-"`
	VariantID   int64     `json:"variant_id"`
	Quantity    int64     `json:"quantity"`
	Price       int64     `json:"price"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
}

// PriceListRule says how many of a variant can be ordered: at least
// MinimumQuantity, in whole cases of CaseQuantity.
type PriceListRule struct {
	model.Model

	ID              int64     `json:"-"`
	PriceListID     int64     `json:"-"`
	VariantID       int64     `json:"variant_id"`
	MinimumQuantity int64     `json:"minimum_quantity"`
	CaseQuantity    int64     `json:"case_quantity"`
	CreatedAt       time.Time `json:"-"`
	UpdatedAt       time.Time `json:"-"`
}

const (
	ApplicationPending  = "pending"
	ApplicationApproved = "approved"
	ApplicationDeclined = "declined"
)

// CompanyApplication is a business that asks for an account.
type CompanyApplication struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id"`
	Status  string `json:"status"`
	// Name is the name of the business.
	Name string `json:"name"`
	// Email is where the person who applied signs in later.
	Email   string           `json:"email"`
	Address db.JSON[Address] `json:"address"`
	Website string           `json:"website"`
	// TaxCertificate is what they entered. Nobody has checked it yet.
	TaxCertificate string `json:"tax_certificate"`
	Message        string `json:"message"`
	// Reply is what staff wrote to them with the decision.
	Reply string `json:"reply"`
	// CompanyID is the account that they got.
	CompanyID *int64     `json:"company_id"`
	UserID    *int64     `json:"user_id"`
	DecidedAt *time.Time `json:"decided_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"-"`

	Company *Company `json:"company,omitzero" model:"belongs_to"`
	User    *User    `json:"user,omitzero" model:"belongs_to"`
}

// WholesaleSettings has a row for each store that changed them.
type WholesaleSettings struct {
	model.Model

	ID                int64  `json:"-"`
	StoreID           int64  `json:"-"`
	TakesApplications bool   `json:"takes_applications"`
	Introduction      string `json:"introduction"`
	// NotifyEmail hears about new applications, and gets the replies to what
	// Slate sends about them.
	NotifyEmail string `json:"notify_email"`
	// PriceListID is what a new account gets unless staff choose another one.
	PriceListID *int64    `json:"price_list_id"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
}
