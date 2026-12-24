package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	// LabelBuying means that the provider hasn't said yet whether it sold it.
	LabelBuying = "buying"
	LabelBought = "bought"
	LabelFailed = "failed"
	LabelVoided = "voided"

	// LabelRefundRequested means that the provider hasn't said yet whether it
	// takes the label back. With LabelRefundPending it did, and the carrier still
	// has to agree.
	LabelRefundRequested = "requested"
	LabelRefundPending   = "pending"
	LabelRefunded        = "refunded"
	LabelRefundRejected  = "rejected"
)

// Box is a size of packaging that a store sends parcels in.
type Box struct {
	model.Model

	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Unit is in or cm.
	Unit string `json:"unit"`
	// WeightGrams is what it weighs when it is empty.
	WeightGrams int64     `json:"weight_grams"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
}

// Parcel keeps sizes and weights as someone typed them. Carriers round up, so
// a pound that became 454 grams would be charged as two.
type Parcel struct {
	Length     float64 `json:"length"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
	Unit       string  `json:"unit"`
	Weight     float64 `json:"weight"`
	WeightUnit string  `json:"weight_unit"`
}

// ShippingLabel is postage that was bought for a parcel, or almost.
type ShippingLabel struct {
	model.Model

	ID      int64 `json:"id"`
	OrderID int64 `json:"-"`
	// FulfillmentID is the parcel that the label is on, once it was bought.
	FulfillmentID *int64 `json:"fulfillment_id"`
	LocationID    *int64 `json:"-"`
	UserID        *int64 `json:"-"`
	Provider      string `json:"-"`
	// Ref is what the provider calls the label, and RateRef the offer it was
	// bought from. QuoteID says which list of offers that was on.
	Ref     string `json:"-"`
	RateRef string `json:"-"`
	QuoteID string `json:"-"`
	Status  string `json:"status"`
	// Refund says how far getting the money back is, or is empty.
	Refund         string `json:"refund"`
	Carrier        string `json:"carrier"`
	Service        string `json:"service"`
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	Test           bool   `json:"test"`
	TrackingNumber string `json:"tracking_number"`
	TrackingURL    string `json:"tracking_url"`
	// Quantities are the units in the parcel, by order item ID.
	Quantities db.JSON[map[string]int64] `json:"-"`
	Parcel     db.JSON[Parcel]           `json:"parcel"`
	// Error is the last thing that went wrong, for staff.
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
