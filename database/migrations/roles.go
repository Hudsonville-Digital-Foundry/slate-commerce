package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRolesTable(ctx context.Context) error {
	err := schema.Create(ctx, "roles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.JSONB("permissions")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		// The role column stays fulfillment for these people, because earlier versions only know that...
		table.ForeignID("role_id").Nullable().Index().Constrained().RestrictOnDelete()
	})
}

func addStoresToUsers(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.JSONB("store_ids").Nullable()
	})
}
