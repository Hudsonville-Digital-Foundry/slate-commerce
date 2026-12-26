package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createEtsyListingsTable(ctx context.Context) error {
	return schema.Create(ctx, "etsy_listings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.String("listing_key")
		table.BigInteger("listing_id").Index()
		table.String("state")
		table.JSONB("kept")
		table.TimestampsTZ()
		table.Unique("sync_connection_id", "listing_key")
	})
}
