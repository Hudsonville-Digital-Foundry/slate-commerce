package models

import (
	"time"

	"go.laravel.com/model"
)

// CustomerSignIn is a code that was emailed to someone who wants to sign in.
// They may not be a customer yet.
type CustomerSignIn struct {
	model.Model

	ID       int64
	Email    string
	Hash     string
	CodeHash string
	Attempts int
	// ExpiresAt is when the code stops working.
	ExpiresAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CustomerSession keeps a customer signed in on one device.
type CustomerSession struct {
	model.Model

	ID         int64
	CustomerID int64
	Hash       string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time

	Customer *Customer `model:"belongs_to"`
}
