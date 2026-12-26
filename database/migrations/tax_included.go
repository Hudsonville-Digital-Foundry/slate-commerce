package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTaxIncludedPrices(ctx context.Context) error {
	err := schema.Alter(ctx, "storefront_settings", func(table *schema.Blueprint) {
		table.Boolean("prices_include_tax").Default(false)
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "repairs", func(table *schema.Blueprint) {
		table.Boolean("taxes_included").Default(false)
	})
}
