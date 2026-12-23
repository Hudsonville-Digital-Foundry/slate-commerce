package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	PaymentPending           = "pending"
	PaymentPaid              = "paid"
	PaymentPartiallyRefunded = "partially_refunded"
	PaymentRefunded          = "refunded"
	PaymentCanceled          = "canceled"

	Unfulfilled        = "unfulfilled"
	PartiallyFulfilled = "partial"
	Fulfilled          = "fulfilled"

	RefundPending   = "pending"
	RefundSucceeded = "succeeded"
	RefundFailed    = "failed"

	ChannelOnline = "online"
	ChannelImport = "import"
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

type Customer struct {
	model.Model

	ID               int64             `json:"id"`
	Email            *string           `json:"email"`
	FirstName        string            `json:"first_name"`
	LastName         string            `json:"last_name"`
	Phone            string            `json:"phone"`
	Address          *db.JSON[Address] `json:"address"`
	AcceptsMarketing bool              `json:"accepts_marketing"`
	Note             string            `json:"note"`
	Tags             db.JSON[[]string] `json:"tags"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`

	Orders []Order `json:"orders,omitzero" model:"has_many"`
}

type Order struct {
	model.Model

	ID         int64   `json:"id"`
	Number     string  `json:"number"`
	Token      string  `json:"-"`
	Channel    string  `json:"channel"`
	ExternalID *string `json:"external_id"`
	// Origin names the connection that the order was copied from. The rest says
	// where it is there.
	SyncConnectionID *int64 `json:"-"`
	Origin           string `json:"origin"`
	OriginPlace      string `json:"origin_place"`
	ExternalNumber   string `json:"external_number"`
	ExternalURL      string `json:"external_url"`
	// ExternalDigest tells whether anything about the original changed.
	ExternalDigest string `json:"-"`

	CartID            *int64            `json:"-"`
	CustomerID        *int64            `json:"customer_id"`
	Email             string            `json:"email"`
	Currency          string            `json:"currency"`
	Subtotal          int64             `json:"subtotal"`
	DiscountTotal     int64             `json:"discount_total"`
	ShippingTotal     int64             `json:"shipping_total"`
	TaxTotal          int64             `json:"tax_total"`
	Total             int64             `json:"total"`
	RefundedTotal     int64             `json:"refunded_total"`
	DiscountCode      string            `json:"discount_code"`
	ShippingMethod    string            `json:"shipping_method"`
	ShippingAddress   *db.JSON[Address] `json:"shipping_address"`
	PaymentStatus     string            `json:"payment_status"`
	FulfillmentStatus string            `json:"fulfillment_status"`
	PaymentProvider   string            `json:"payment_provider"`
	PaymentRef        string            `json:"-"`
	PaymentURL        string            `json:"-"`
	// Attention says why a person should look at this order, or is empty.
	Attention  string     `json:"attention"`
	Note       string     `json:"note"`
	PlacedAt   time.Time  `json:"placed_at"`
	ExpiresAt  *time.Time `json:"-"`
	PaidAt     *time.Time `json:"paid_at"`
	CanceledAt *time.Time `json:"canceled_at"`
	CreatedAt  time.Time  `json:"-"`
	UpdatedAt  time.Time  `json:"updated_at"`

	Items        []OrderItem   `json:"items,omitzero" model:"has_many"`
	Fulfillments []Fulfillment `json:"fulfillments,omitzero" model:"has_many"`
	Refunds      []Refund      `json:"refunds,omitzero" model:"has_many"`
	Customer     *Customer     `json:"customer,omitzero" model:"belongs_to"`
}

// Collected reports whether the order's money has been taken.
func (o Order) Collected() bool {
	return o.PaymentStatus == PaymentPaid || o.PaymentStatus == PaymentPartiallyRefunded || o.PaymentStatus == PaymentRefunded
}

type OrderItem struct {
	model.Model

	ID                int64     `json:"id"`
	OrderID           int64     `json:"-"`
	VariantID         *int64    `json:"variant_id"`
	Title             string    `json:"title"`
	VariantTitle      string    `json:"variant_title"`
	SKU               string    `json:"sku"`
	Price             int64     `json:"price"`
	Quantity          int64     `json:"quantity"`
	Discount          int64     `json:"discount"`
	Tax               int64     `json:"tax"`
	Total             int64     `json:"total"`
	RequiresShipping  bool      `json:"requires_shipping"`
	WeightGrams       int64     `json:"weight_grams"`
	FulfilledQuantity int64     `json:"fulfilled_quantity"`
	RemovedQuantity   int64     `json:"removed_quantity"`
	ReturnedQuantity  int64     `json:"returned_quantity"`
	ExternalVariantID string    `json:"-"`
	CreatedAt         time.Time `json:"-"`
	UpdatedAt         time.Time `json:"-"`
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

type FulfilledItem struct {
	OrderItemID int64  `json:"order_item_id"`
	Title       string `json:"title"`
	Quantity    int64  `json:"quantity"`
}

type Fulfillment struct {
	model.Model

	ID              int64                    `json:"id"`
	OrderID         int64                    `json:"-"`
	TrackingCompany string                   `json:"tracking_company"`
	TrackingNumber  string                   `json:"tracking_number"`
	TrackingURL     string                   `json:"tracking_url"`
	Items           db.JSON[[]FulfilledItem] `json:"items"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"-"`
}

type Refund struct {
	model.Model

	ID          int64  `json:"id"`
	OrderID     int64  `json:"-"`
	Key         string `json:"-"`
	Amount      int64  `json:"amount"`
	Reason      string `json:"reason"`
	Status      string `json:"status"`
	ProviderRef string `json:"-"`
	Error       string `json:"error"`
	// Restock maps order item IDs to the units to put back on sale.
	Restock   db.JSON[map[string]int64] `json:"-"`
	CreatedAt time.Time                 `json:"created_at"`
	UpdatedAt time.Time                 `json:"-"`
}
