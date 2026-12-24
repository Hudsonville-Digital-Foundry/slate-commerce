// Package label is the contract between Slate and the modules that buy
// shipping labels.
package label

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Refused is a clear no from the provider, which repeating the call won't
// change. Any other error means that the outcome isn't known.
type Refused struct {
	// Message tells staff why.
	Message string
}

func (r *Refused) Error() string { return r.Message }

type Status string

const (
	// Pending labels are still being made.
	Pending Status = "pending"
	Bought  Status = "bought"
	// Voiding labels can't be used anymore, but the carrier hasn't agreed to
	// return the money yet.
	Voiding Status = "voiding"
	Voided  Status = "voided"
	// Kept means that the carrier won't return the money, usually because the
	// label was used.
	Kept Status = "kept"
)

// Provider buys labels from carriers.
type Provider interface {
	// Rates quotes what a parcel costs to send. When there is no way to send it,
	// it returns Refused with the reason.
	Rates(ctx context.Context, shipment Shipment) ([]Rate, error)
	// Buy pays for a label. When Purchase.Again is set, an earlier call may have
	// bought it already, and Buy must find that label instead of buying another.
	Buy(ctx context.Context, purchase Purchase) (Label, error)
	// Lookup reports a label's current state, with an address of its file that
	// works now.
	Lookup(ctx context.Context, ref string) (Label, error)
	// Void asks for the money of an unused label back. Repeating a call must be
	// harmless.
	Void(ctx context.Context, ref string) (Label, error)
}

// Shipment is one parcel to send within a country.
type Shipment struct {
	From   models.Address
	To     models.Address
	Parcel models.Parcel
}

type Rate struct {
	// Ref is the provider's reference for this offer.
	Ref     string `json:"ref"`
	Carrier string `json:"carrier"`
	Service string `json:"service"`
	// Amount is in the currency's smallest unit, such as cents.
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	// Days is how long the carrier expects to take, or zero when it doesn't say.
	Days int `json:"days"`
	// Test rates lead to labels that cost nothing and that carriers refuse.
	Test bool `json:"test"`
}

type Purchase struct {
	// Key names this purchase, and stays the same when Slate tries again.
	Key     string
	RateRef string
	Again   bool
}

type Label struct {
	Ref            string
	Status         Status
	TrackingNumber string
	TrackingURL    string
	// FileURL is where to print the label from. It may stop working after a while.
	FileURL string
}
