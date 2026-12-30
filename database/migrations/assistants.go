package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAssistantTables is for the AI assistants that staff connect. Only hashes of
// their codes and tokens are kept.
func createAssistantTables(ctx context.Context) error {
	err := schema.Create(ctx, "assistant_clients", func(table *schema.Blueprint) {
		table.ID()
		table.String("client_id").Unique()
		table.String("name")
		table.JSONB("redirect_uris")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "assistant_codes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Index().Constrained().CascadeOnDelete()
		table.String("hash").Unique()
		table.Text("client_id")
		table.String("name")
		table.Text("redirect_uri")
		table.String("challenge")
		table.Text("resource")
		table.Boolean("can_change").Default(false)
		table.TimestampTZ("expires_at")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "assistant_connections", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Index().Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("client_id").Default("")
		table.Text("resource")
		table.Boolean("can_change").Default(false)
		table.String("hash").Unique()
		table.TimestampTZ("expires_at").Nullable()
		table.String("refresh_hash").Nullable().Unique()
		table.String("last_refresh_hash").Nullable().Index()
		table.TimestampTZ("refresh_expires_at").Nullable()
		table.TimestampTZ("refreshed_at").Nullable()
		table.TimestampTZ("last_used_at").Nullable()
		table.TimestampsTZ()
	})
}
