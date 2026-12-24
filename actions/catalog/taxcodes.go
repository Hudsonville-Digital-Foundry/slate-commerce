package catalog

import (
	"context"
	"log/slog"
	"slices"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// CheckTaxCode refuses a code that the store's tax provider doesn't have. It
// would refuse to work out the tax on every order with the product.
func CheckTaxCode(ctx context.Context, code *string) error {
	if code == nil || *code == "" {
		return nil
	}

	codes, err := module.From(ctx).TaxCodes(ctx)
	if err != nil {
		slog.WarnContext(ctx, "a tax code could not be checked", "code", *code, "error", err)

		return nil
	}

	if len(codes) > 0 && !slices.ContainsFunc(codes, func(c tax.Code) bool { return c.ID == *code }) {
		return &Problem{"tax_code", "Your tax service doesn't have this tax code. Choose one from the list."}
	}

	return nil
}
