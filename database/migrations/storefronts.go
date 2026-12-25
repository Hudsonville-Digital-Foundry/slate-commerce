package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createStorefrontSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, "storefront_settings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Unique().Constrained().CascadeOnDelete()
		table.String("stock_counts").Default("never")
		table.Integer("low_stock").Default(5)
		table.TimestampsTZ()
	})
}
