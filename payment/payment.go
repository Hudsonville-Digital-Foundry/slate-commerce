// Package payment is the contract between Slate and the modules that take
// payments.
package payment

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

var (
	// ErrInvalidWebhook is returned by ParseWebhook for a request that the
	// provider didn't send.
	ErrInvalidWebhook = errors.New("payment: invalid webhook")
	// ErrRefused wraps an answer from the provider that repeating the call
	// won't change. Any other error means that the outcome isn't known.
	ErrRefused = errors.New("payment: refused by the provider")
)

type Status string

const (
	// Pending payments can still be paid.
	Pending Status = "pending"
	// Paid payments have been collected in full.
	Paid Status = "paid"
	// Canceled payments can never be paid.
	Canceled Status = "canceled"
)

// Provider takes payments on a page that it hosts, so card details never
// reach Slate.
type Provider interface {
	// Label is the name shoppers see at checkout.
	Label() string
	// Start creates a payment and returns where to send the shopper. Repeating
	// a call with the same Request.Key must not create a second payment.
	Start(ctx context.Context, req Request) (Session, error)
	// Lookup reports a payment's current state. Where a payment that the
	// shopper approved still has to be collected, it collects it first.
	Lookup(ctx context.Context, ref string) (Payment, error)
	// Cancel stops a pending payment from being paid and reports the state it
	// ended in, which is Paid when the shopper paid first.
	Cancel(ctx context.Context, ref string) (Payment, error)
	// Refund returns money and reports the provider's reference for it.
	// Repeating a call with the same Refund.Key must not refund twice.
	Refund(ctx context.Context, refund Refund) (ref string, err error)
	// ParseWebhook verifies a webhook and returns the reference of the payment
	// to look up again, or "" when the event doesn't concern a payment.
	ParseWebhook(ctx context.Context, header http.Header, body []byte) (ref string, err error)
}

// Tester is a provider that can be set up to accept test payments, which
// confirm orders without taking money. Slate warns staff while it is.
type Tester interface {
	TakesNoMoney(ctx context.Context) (bool, error)
}

// Request describes an order to be paid. Amounts are in the currency's
// smallest unit, such as cents, and the items add up to Amount.
type Request struct {
	Key       string
	Reference string
	Email     string
	Currency  string
	Amount    int64
	Items     []Item
	// ShipTo is nil when there is nothing to deliver.
	ShipTo    *models.Address
	ExpiresAt time.Time
	ReturnURL string
	CancelURL string
}

type Item struct {
	Name   string
	Amount int64
}

type Session struct {
	Ref string
	URL string
}

type Payment struct {
	Status   Status
	Amount   int64
	Currency string
}

type Refund struct {
	Key        string
	PaymentRef string
	Amount     int64
	Currency   string
}
