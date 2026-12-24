package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	ReviewPending   = "pending"
	ReviewPublished = "published"
	ReviewRejected  = "rejected"
)

// Review is what a customer thinks of a product.
type Review struct {
	model.Model

	ID         int64   `json:"id"`
	ProductID  int64   `json:"product_id"`
	CustomerID *int64  `json:"customer_id"`
	ExternalID *string `json:"-"`
	// Name is how the shop shows who wrote it.
	Name   string `json:"name"`
	Rating int    `json:"rating"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	// Verified says that the customer bought the product.
	Verified   bool      `json:"verified"`
	Status     string    `json:"status"`
	Reply      string    `json:"reply"`
	ReviewedAt time.Time `json:"reviewed_at"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`

	Product  *Product  `json:"product,omitzero" model:"belongs_to"`
	Customer *Customer `json:"customer,omitzero" model:"belongs_to"`
}
