// Package tax is the contract between Slate and the modules that work out
// sales tax. Slate uses its own fixed rates unless a module takes over.
package tax

import (
	"context"
	"errors"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

var (
	// ErrIncomplete is returned by Calculate when the address doesn't say enough
	// yet, such as one without a postal code.
	ErrIncomplete = errors.New("tax: the address is incomplete")
	// ErrAddress is returned by Calculate for an address that doesn't exist.
	ErrAddress = errors.New("tax: the address isn't known")
)

// Provider works out the taxes on a sale. After an error other than
// ErrIncomplete and ErrAddress, Slate uses the store's own rates.
type Provider interface {
	Calculate(ctx context.Context, sale Sale) (Result, error)
}

// Classifier is a provider with codes for kinds of goods, because food and
// clothing, for example, are taxed differently from place to place.
type Classifier interface {
	Codes(ctx context.Context) ([]Code, error)
}

// Tester is a provider that can be set up with a test account, whose answers
// aren't meant for real orders. Slate warns staff while it is.
type Tester interface {
	Testing(ctx context.Context) (bool, error)
}

type Code struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Sale struct {
	Address  models.Address
	Currency string
	// Lines holds the price of each line after discounts.
	Lines    []Line
	Shipping int64
	// Included says that the tax is already in the amounts and in Shipping. The
	// result says how much of them it is.
	Included bool
	// Exempt is true for a buyer who doesn't pay tax, such as a shop that sells
	// the goods on. The result has no taxes then, but a provider can still keep
	// a record of the sale.
	Exempt bool
	// Delivered is false when nothing has to be sent, such as for downloads.
	Delivered bool
}

type Line struct {
	// ID tells the lines of all carts apart.
	ID        int64
	VariantID int64
	SKU       string
	// Code is one of the provider's codes, or empty for its usual one.
	Code string
	// Amount is for all units together.
	Amount   int64
	Quantity int64
	Taxable  bool
}

// Result holds the taxes on each line, in the order of Sale.Lines, and the
// taxes on shipping. Orders keep all of them, for tax reports.
type Result struct {
	// Reference is what the provider knows this calculation by. The order keeps
	// it, so that a module can report the sale once it is paid.
	Reference string
	Lines     [][]Tax
	Shipping  []Tax
}

type Tax struct {
	Name string
	// Jurisdiction is who the tax is for, such as US-MI. It may be empty.
	Jurisdiction string
	// RatePPM is in millionths, so 6% is 60000. Nil means that it isn't known.
	RatePPM *int64
	Amount  int64
}

// Sum adds taxes up.
func Sum(taxes []Tax) (total int64) {
	for _, t := range taxes {
		total += t.Amount
	}

	return total
}

// Total is what an amount comes to with its tax, which may be in it already.
func Total(amount, due int64, included bool) int64 {
	if included {
		return amount
	}

	return amount + due
}
