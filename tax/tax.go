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

// Result holds the tax on each line, in the order of Sale.Lines, and the tax
// on shipping.
type Result struct {
	Lines    []int64
	Shipping int64
}
