package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addStaffEmails(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		// Set until someone accepts their invitation...
		table.TimestampTZ("invited_at").Nullable()
		// Null for someone who hasn't chosen yet...
		table.JSONB("alerts").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "staff_links", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("hash").Unique()
		table.TimestampTZ("expires_at")
		table.TimestampsTZ()
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "low_stock_notices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Unique().Constrained().CascadeOnDelete()
		table.TimestampsTZ()
	})
}
