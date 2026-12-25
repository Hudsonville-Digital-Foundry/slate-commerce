package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createListingTables(ctx context.Context) error {
	err := schema.Create(ctx, "sync_listings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.ForeignID("product_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Nullable().Constrained().CascadeOnDelete()
		table.JSONB("details")
		table.String("status").Index()
		table.String("external_id").Default("")
		table.Text("url").Default("")
		table.Text("error").Default("")
		table.Integer("attempts").Default(0)
		table.TimestampTZ("retry_at").Nullable()
		table.TimestampsTZ()
		table.Index("product_id")
		table.Index("variant_id")
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "create unique index sync_listings_subject_unique on sync_listings (sync_connection_id, product_id, coalesce(variant_id, 0))")
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "ebay_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.String("sku")
		table.String("listing_key").Index()
		table.Boolean("grouped").Default(false)
		table.BigInteger("quantity").Default(0)
		table.BigInteger("sold").Default(0)
		table.TimestampTZ("counted_at")
		table.TimestampsTZ()
		table.Unique("sync_connection_id", "sku")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.String("external_buyer").Default("")
	})
}
