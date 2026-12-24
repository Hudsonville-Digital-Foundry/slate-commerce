package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// belongsToStore says which store a table's rows were made in or for. Rows
// that don't say, such as those of an earlier version, are the first store's.
func belongsToStore(table *schema.Blueprint) {
	table.ForeignID("store_id").Default(1).Constrained().RestrictOnDelete()
	table.Index("store_id")
}

func createStoresTable(ctx context.Context) error {
	err := schema.Create(ctx, "stores", func(table *schema.Blueprint) {
		table.ID()
		// The settings of the first store are in the environment, so these are
		// empty for it...
		table.String("name").Default("")
		table.String("url").Nullable().Unique()
		table.String("site_url").Default("")
		table.String("email").Default("")
		table.String("reply_to").Default("")
		table.ForeignID("price_list_id").Nullable().Constrained().RestrictOnDelete()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = run(ctx,
		"insert into stores (id, created_at, updated_at) overriding system value values (1, now(), now())",
		"select setval(pg_get_serial_sequence('stores', 'id'), 1)",
	)
	if err != nil {
		return err
	}

	for _, table := range []string{
		"carts", "orders", "shipping_rates", "discounts", "collections", "redirects", "site_releases", "imports", "sync_connections",
		"trade_ins", "trade_in_rates", "consignments", "consignment_entries", "consignment_payouts", "repairs", "credit_entries", "lots",
	} {
		if err := schema.Alter(ctx, table, belongsToStore); err != nil {
			return err
		}
	}

	for _, table := range []string{"company_applications", "wholesale_settings"} {
		err := schema.Alter(ctx, table, func(table *schema.Blueprint) {
			table.Foreign("store_id").References("stores", "id").RestrictOnDelete()
		})
		if err != nil {
			return err
		}
	}

	// A product without any of these is sold in the first store...
	err = schema.Create(ctx, "product_store", func(table *schema.Blueprint) {
		table.ForeignID("product_id").Constrained().CascadeOnDelete()
		table.ForeignID("store_id").Constrained().RestrictOnDelete()
		table.Primary("product_id", "store_id")
		table.Index("store_id")
	})
	if err != nil {
		return err
	}

	// Earlier versions show whichever release is active, and allow only one. So
	// that is the first store's, and the others have a live one instead...
	err = schema.Alter(ctx, "site_releases", func(table *schema.Blueprint) {
		table.Boolean("live").Default(false)
	})
	if err != nil {
		return err
	}

	return run(ctx, "create unique index site_releases_live_unique on site_releases (store_id) where live")
}
