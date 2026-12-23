// Package tax is the contract between Slate and the modules that work out
// sales tax. Slate uses its own fixed rates unless a module takes over.
package tax

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type Provider interface {
	Calculate(ctx context.Context, sale Sale) (Result, error)
}

type Sale struct {
	Address  models.Address
	Currency string
	// Lines holds the price of each line after discounts.
	Lines    []Line
	Shipping int64
}

type Line struct {
	VariantID int64
	Amount    int64
	Taxable   bool
}

// Result holds the taxes on each line, in the order of Sale.Lines, and the
// taxes on shipping. Orders keep all of them, for tax reports.
type Result struct {
	Lines    [][]Tax
	Shipping []Tax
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
