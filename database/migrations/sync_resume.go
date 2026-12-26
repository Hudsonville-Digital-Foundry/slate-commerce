package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addFullReadProgress(ctx context.Context) error {
	err := schema.Alter(ctx, "sync_connections", func(table *schema.Blueprint) {
		table.TimestampTZ("full_read_started_at").Nullable()
		table.Text("full_read_bookmark").Default("")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "sync_sightings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.Boolean("variant")
		table.String("external_id")
		table.TimestampsTZ()
		table.Unique("sync_connection_id", "variant", "external_id")
	})
}
