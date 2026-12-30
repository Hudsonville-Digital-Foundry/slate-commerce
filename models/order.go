package models

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	// OrderPending waits for the shopper to pay at checkout, and ends by itself
	// when they don't.
	OrderPending   = "pending"
	OrderOpen      = "open"
	OrderCompleted = "completed"
	OrderCanceled  = "canceled"

	// What an order's payments come to. Slate doesn't set authorized or partially
	// paid by itself yet.
	PaymentPending           = "pending"
	PaymentAuthorized        = "authorized"
	PaymentPartiallyPaid     = "partially_paid"
	PaymentPaid              = "paid"
	PaymentPartiallyRefunded = "partially_refunded"
	PaymentRefunded          = "refunded"
	PaymentVoided            = "voided"
	PaymentExpired           = "expired"

	Unfulfilled        = "unfulfilled"
	PartiallyFulfilled = "partial"
	Fulfilled          = "fulfilled"

	FulfillmentSent     = "sent"
	FulfillmentCanceled = "canceled"

	RefundPending   = "pending"
	RefundSucceeded = "succeeded"
	RefundFailed    = "failed"

	SourceOnline = "online"
	SourceImport = "import"
)

type Address struct {
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	Company    string `json:"company"`
	Address1   string `json:"address1"`
	Address2   string `json:"address2"`
	City       string `json:"city"`
	Region     string `json:"region"`
	PostalCode string `json:"postal_code"`
	Country    string `json:"country"`
	Phone      string `json:"phone"`
}

// Empty reports whether an address doesn't say where anything is.
func (a Address) Empty() bool {
	return a.Address1+a.Address2+a.City+a.Region+a.PostalCode+a.Country == ""
}

type Customer struct {
	model.Model

	ID               int64             `json:"id"`
	Email            *string           `json:"email"`
	FirstName        string            `json:"first_name"`
	LastName         string            `json:"last_name"`
	Phone            string            `json:"phone"`
	AcceptsMarketing bool              `json:"accepts_marketing"`
	Note             string            `json:"note"`
	Tags             db.JSON[[]string] `json:"tags"`
	// SignedInAt is when the customer last signed in to their account.
	SignedInAt *time.Time `json:"signed_in_at"`
	// StoreCredit is the sum of their credit entries. It is below zero when they
	// spent credit in two places before either knew of the other.
	StoreCredit int64 `json:"store_credit"`
	// CompanyID is set for someone who buys for a business account.
	CompanyID *int64 `json:"company_id"`
	// Birthday is a month and a day, such as 02-29, or empty.
	Birthday string `json:"-"`
	// ReferralCode is what the customer gives to friends. It is made when they
	// first need it.
	ReferralCode *string `json:"-"`
	// CodePhone is a number that the customer confirmed, to get codes to sign in
	// with. It is empty for most.
	CodePhone string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Orders    []Order           `json:"orders,omitzero" model:"has_many"`
	Addresses []CustomerAddress `json:"addresses,omitzero" model:"has_many"`
	Company   *Company          `json:"company,omitzero" model:"belongs_to"`
}

// CustomerAddress is an entry in a customer's address book. Orders keep their
// own copy of where they went.
type CustomerAddress struct {
	model.Model

	ID         int64     `json:"id"`
	CustomerID int64     `json:"-"`
	FirstName  string    `json:"first_name"`
	LastName   string    `json:"last_name"`
	Company    string    `json:"company"`
	Address1   string    `json:"address1" db:"address1"`
	Address2   string    `json:"address2" db:"address2"`
	City       string    `json:"city"`
	Region     string    `json:"region"`
	PostalCode string    `json:"postal_code"`
	Country    string    `json:"country"`
	Phone      string    `json:"phone"`
	IsDefault  bool      `json:"is_default"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`
}

func (a CustomerAddress) Address() Address {
	return Address{
		FirstName: a.FirstName, LastName: a.LastName, Company: a.Company, Address1: a.Address1, Address2: a.Address2,
		City: a.City, Region: a.Region, PostalCode: a.PostalCode, Country: a.Country, Phone: a.Phone,
	}
}

// Property is something that a shopper asked for on a line, such as the name to
// engrave, or a choice that they made, such as a size.
type Property struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Properties []Property

// MarshalJSON writes an empty list instead of null.
func (p Properties) MarshalJSON() ([]byte, error) {
	if p == nil {
		p = Properties{}
	}

	return json.Marshal([]Property(p))
}

type Order struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id" db:",default"`
	Number  string `json:"number"`
	Token   string `json:"-"`
	// Source is online for this store's own checkout, or says which system the
	// order came from.
	Source     string  `json:"source"`
	ExternalID *string `json:"external_id"`
	// Origin names the connection that the order was copied from. The rest says
	// where it is there.
	SyncConnectionID *int64 `json:"-"`
	Origin           string `json:"origin"`
	OriginPlace      string `json:"origin_place"`
	ExternalNumber   string `json:"external_number"`
	ExternalURL      string `json:"external_url"`
	// ExternalBuyer is what the other system calls the buyer.
	ExternalBuyer string `json:"external_buyer"`
	// ExternalDigest tells whether anything about the original changed.
	ExternalDigest string `json:"-"`

	CartID     *int64 `json:"-"`
	CustomerID *int64 `json:"customer_id"`
	// CompanyID is the business account that the order was placed for.
	CompanyID     *int64 `json:"company_id"`
	Email         string `json:"email"`
	Currency      string `json:"currency"`
	Subtotal      int64  `json:"subtotal"`
	DiscountTotal int64  `json:"discount_total"`
	ShippingTotal int64  `json:"shipping_total"`
	TaxTotal      int64  `json:"tax_total"`
	Total         int64  `json:"total"`
	// TipTotal is what the customer gave on top of Total, at a counter.
	TipTotal       int64  `json:"tip_total"`
	RefundedTotal  int64  `json:"refunded_total"`
	ShippingMethod string `json:"shipping_method"`
	// ShippingRateID is empty when nobody chose a rate in Slate.
	ShippingRateID  string            `json:"shipping_rate_id"`
	ShippingAddress *db.JSON[Address] `json:"shipping_address"`
	// BillingAddress is nil when it is the same as the shipping address.
	BillingAddress *db.JSON[Address] `json:"billing_address"`
	// TaxesIncluded says that the prices already have the tax in them.
	TaxesIncluded bool `json:"taxes_included"`
	// TaxProvider is the module that worked out the tax, or empty for the store's
	// own rates, and TaxReference is what it knows the calculation by.
	TaxProvider  string `json:"-"`
	TaxReference string `json:"-"`
	// TaxEstimated says that the provider didn't answer, so that the store's own
	// rates were used after all.
	TaxEstimated bool `json:"-"`
	// TaxExempt says that the company paid no tax, because of TaxCertificate.
	TaxExempt         bool   `json:"tax_exempt"`
	TaxCertificate    string `json:"tax_certificate"`
	Status            string `json:"status"`
	PaymentStatus     string `json:"payment_status"`
	FulfillmentStatus string `json:"fulfillment_status"`
	// Attention says why a person should look at this order, or is empty.
	Attention string `json:"attention"`
	Note      string `json:"note"`
	// PONumber is what the customer's own books know the order by.
	PONumber string `json:"po_number" db:"po_number"`
	// TextPhone is the number that the customer wants texts about it on, or empty.
	TextPhone string `json:"text_phone"`
	// PlacedByID is the member of staff who entered the order, or nil.
	PlacedByID *int64 `json:"placed_by_id"`
	// SubscriptionID is set for an order that a subscription placed by itself.
	SubscriptionID *int64    `json:"subscription_id"`
	PlacedAt       time.Time `json:"placed_at"`
	// DueAt is when an order has to be paid that wasn't paid at the checkout.
	DueAt      *time.Time `json:"due_at"`
	ExpiresAt  *time.Time `json:"-"`
	PaidAt     *time.Time `json:"paid_at"`
	CanceledAt *time.Time `json:"canceled_at"`
	CreatedAt  time.Time  `json:"-"`
	UpdatedAt  time.Time  `json:"updated_at"`

	Items        []OrderItem     `json:"items,omitzero" model:"has_many"`
	Fulfillments []Fulfillment   `json:"fulfillments,omitzero" model:"has_many"`
	Refunds      []Refund        `json:"refunds,omitzero" model:"has_many"`
	Payments     []Payment       `json:"payments,omitzero" model:"has_many"`
	Labels       []ShippingLabel `json:"labels,omitzero" model:"has_many"`
	TaxLines     []TaxLine       `json:"tax_lines,omitzero" model:"has_many"`
	Discounts    []OrderDiscount `json:"discounts,omitzero" model:"has_many"`
	Customer     *Customer       `json:"customer,omitzero" model:"belongs_to"`
	Company      *Company        `json:"company,omitzero" model:"belongs_to"`
	PlacedBy     *User           `json:"placed_by,omitzero" model:"belongs_to"`
}

// Collected reports whether the order's money has been taken.
func (o Order) Collected() bool {
	return o.PaymentStatus == PaymentPaid || o.PaymentStatus == PaymentPartiallyRefunded || o.PaymentStatus == PaymentRefunded
}

// Owed reports whether the customer still has to pay for an order that is
// certain already.
func (o Order) Owed() bool {
	return o.DueAt != nil && o.Status != OrderCanceled && !o.Collected()
}

// Sendable reports whether the order may leave: it is paid, or the customer has
// time to pay.
func (o Order) Sendable() bool {
	return o.Collected() || o.Owed() && o.DueAt.After(o.PlacedAt)
}

// StatusElsewhere is the status of an order that another system looks after.
func (o Order) StatusElsewhere() string {
	switch {
	case o.CanceledAt != nil || o.PaymentStatus == PaymentVoided || o.PaymentStatus == PaymentExpired:
		return OrderCanceled
	case o.PaymentStatus == PaymentRefunded, o.Collected() && o.FulfillmentStatus == Fulfilled:
		return OrderCompleted
	}

	return OrderOpen
}

// ManualPayments are the ways to pay that Slate has no part in. They take the
// place of the provider of a payment.
var ManualPayments = []string{"check", "transfer", "cash", "other"}

// Payment is money that was asked for with one provider.
type Payment struct {
	model.Model

	ID       int64      `json:"id"`
	OrderID  int64      `json:"-"`
	Provider string     `json:"provider"`
	Ref      string     `json:"-"`
	URL      string     `json:"-"`
	Status   string     `json:"status"`
	Amount   int64      `json:"amount"`
	Currency string     `json:"currency"`
	PaidAt   *time.Time `json:"paid_at"`
	// Note and UserID are for a payment that staff recorded.
	Note   string `json:"note"`
	UserID *int64 `json:"user_id"`
	// Card is the saved card that is charged for a subscription, as its provider
	// knows it. It is empty when the customer pays by themselves.
	Card      string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

// Manual reports whether staff recorded the payment.
func (p Payment) Manual() bool { return slices.Contains(ManualPayments, p.Provider) }

// TaxLine is one tax on an item, or on the delivery when it has no item.
type TaxLine struct {
	model.Model

	ID           int64     `json:"id"`
	OrderID      int64     `json:"-"`
	OrderItemID  *int64    `json:"order_item_id"`
	Name         string    `json:"name"`
	Jurisdiction string    `json:"jurisdiction"`
	RatePPM      *int64    `json:"rate_ppm" db:"rate_ppm"`
	Amount       int64     `json:"amount"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}

// OrderDiscount is a discount as it was when the order was placed.
type OrderDiscount struct {
	model.Model

	ID         int64     `json:"id"`
	OrderID    int64     `json:"-"`
	DiscountID *int64    `json:"discount_id"`
	Code       string    `json:"code"`
	Title      string    `json:"title"`
	Amount     int64     `json:"amount"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`
}

type OrderItem struct {
	model.Model

	ID           int64  `json:"id"`
	OrderID      int64  `json:"-"`
	ProductID    *int64 `json:"product_id"`
	VariantID    *int64 `json:"variant_id"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	SKU          string `json:"sku"`
	// Options are what the variant was, such as Size: Small.
	Options    db.JSON[Properties] `json:"options"`
	Properties db.JSON[Properties] `json:"properties"`
	// Plan is what the customer subscribed to with this line, or nil.
	Plan              *db.JSON[OrderPlan] `json:"plan"`
	Price             int64               `json:"price"`
	Quantity          int64               `json:"quantity"`
	Discount          int64               `json:"discount"`
	Tax               int64               `json:"tax"`
	Total             int64               `json:"total"`
	RequiresShipping  bool                `json:"requires_shipping"`
	WeightGrams       int64               `json:"weight_grams"`
	FulfilledQuantity int64               `json:"fulfilled_quantity"`
	RemovedQuantity   int64               `json:"removed_quantity"`
	ReturnedQuantity  int64               `json:"returned_quantity"`
	// MadeQuantity is how many weren't in stock when it was ordered, so that they
	// are made for this order.
	MadeQuantity int64 `json:"made_quantity"`
	// Cost is what one of these cost the store when it was sold, or nil when
	// that isn't known.
	Cost *int64 `json:"-"`
	// ExternalID and ExternalVariantID are what another system calls this line
	// and what was sold on it.
	ExternalID        string    `json:"-"`
	ExternalVariantID string    `json:"-"`
	CreatedAt         time.Time `json:"-"`
	UpdatedAt         time.Time `json:"-"`

	// Components is what was in a bundle when it was ordered.
	Components []OrderItemComponent `json:"bundle,omitzero" model:"has_many"`
}

// MadeNote tells the customer which units take longer, or is empty.
func (i OrderItem) MadeNote() string {
	switch {
	case i.MadeQuantity <= 0:
		return ""
	case i.MadeQuantity >= i.Quantity:
		return "Made to order"
	}

	return fmt.Sprintf("%d in stock, %d made to order", i.Quantity-i.MadeQuantity, i.MadeQuantity)
}

// OrderItemComponent is something in a bundle that was ordered. Quantity is how
// many of it are in one bundle.
type OrderItemComponent struct {
	model.Model

	ID           int64     `json:"-"`
	OrderItemID  int64     `json:"-"`
	VariantID    int64     `json:"variant_id"`
	Title        string    `json:"title"`
	VariantTitle string    `json:"variant_title"`
	SKU          string    `json:"sku"`
	Quantity     int64     `json:"quantity"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}

// Unfulfilled is how many units still have to be sent.
func (i OrderItem) Unfulfilled() int64 {
	return i.Quantity - i.FulfilledQuantity - i.RemovedQuantity
}

// Allocation holds committed stock at a location for an order item.
type Allocation struct {
	model.Model

	ID          int64
	OrderItemID int64
	VariantID   int64
	LocationID  int64
	Quantity    int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Fulfillment is a parcel, or anything else that was handed over at once.
type Fulfillment struct {
	model.Model

	ID      int64  `json:"id"`
	OrderID int64  `json:"-"`
	Status  string `json:"status"`
	// LocationID is nil when it left from more than one location, or when nobody
	// counts what was in it.
	LocationID      *int64    `json:"location_id"`
	UserID          *int64    `json:"user_id"`
	TrackingCompany string    `json:"tracking_company"`
	Service         string    `json:"service"`
	TrackingNumber  string    `json:"tracking_number"`
	TrackingURL     string    `json:"tracking_url"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"-"`

	Items []FulfillmentItem `json:"items,omitzero" model:"has_many"`
	User  *User             `json:"user,omitzero" model:"belongs_to"`
}

type FulfillmentItem struct {
	model.Model

	ID            int64     `json:"-"`
	FulfillmentID int64     `json:"-"`
	OrderItemID   int64     `json:"order_item_id"`
	Quantity      int64     `json:"quantity"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`
}

type Refund struct {
	model.Model

	ID      int64 `json:"id"`
	OrderID int64 `json:"-"`
	// PaymentID is the payment that the money goes back to.
	PaymentID   *int64 `json:"payment_id"`
	UserID      *int64 `json:"user_id"`
	Key         string `json:"-"`
	Amount      int64  `json:"amount"`
	Reason      string `json:"reason"`
	Status      string `json:"status"`
	ProviderRef string `json:"-"`
	Error       string `json:"error"`
	// AsCredit says that the customer got store credit for it.
	AsCredit  bool      `json:"as_credit"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	Items []RefundItem `json:"items,omitzero" model:"has_many"`
	User  *User        `json:"user,omitzero" model:"belongs_to"`
}

// RefundItem is what a refund puts back on sale.
type RefundItem struct {
	model.Model

	ID          int64     `json:"-"`
	RefundID    int64     `json:"-"`
	OrderItemID int64     `json:"order_item_id"`
	Quantity    int64     `json:"quantity"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
}
