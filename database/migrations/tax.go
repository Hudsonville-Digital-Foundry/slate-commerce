package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTaxProviders(ctx context.Context) error {
	err := schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.String("tax_provider").Default("")
		table.String("tax_reference").Default("")
		table.Boolean("tax_estimated").Default(false)
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.String("tax_code").Default("")
	})
}
