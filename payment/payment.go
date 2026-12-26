// Package payment is the contract between Slate and the modules that take
// payments.
package payment

import (
	"context"
	"errors"
	"fmt"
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
	// ErrDeclined is an ErrRefused that only another card can help with.
	ErrDeclined = fmt.Errorf("%w: the card was declined", ErrRefused)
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

// Keeper is a provider that can keep a customer's card, and charge it later when
// the customer isn't there.
type Keeper interface {
	Provider
	// AskCard sends the customer to a page where they give another card, without
	// paying anything.
	AskCard(ctx context.Context, req CardRequest) (Session, error)
	// Kept returns the card that a payment with Request.KeepCard left behind, or
	// one that AskCard asked for. It is empty as long as there isn't one.
	Kept(ctx context.Context, ref string) (Card, error)
	// Charge takes a payment from a card. When it returns no error, the payment
	// is Paid. ErrDeclined and ErrRefused mean that no money was taken. After any
	// other error, repeating the call with the same Charge.Key and Repeated must
	// not take the money twice, however much later that is.
	Charge(ctx context.Context, charge Charge) (ref string, payment Payment, err error)
}

// Card is a card that a provider keeps. Slate never knows its number.
type Card struct {
	Ref string
	// Label is what the customer knows it by, such as "Visa ending in 4242".
	Label string
}

type CardRequest struct {
	Key string
	// Card is the one that it replaces, or empty when there is none.
	Card      string
	Currency  string
	ReturnURL string
	CancelURL string
}

type Charge struct {
	Key       string
	Card      string
	Reference string
	Amount    int64
	Currency  string
	// Repeated says that the same charge was tried before, and that nobody knows
	// what became of it.
	Repeated bool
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
	// KeepCard asks a Keeper to keep the card for the orders that follow.
	KeepCard bool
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
