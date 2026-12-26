package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSyncDirectionsTable(ctx context.Context) error {
	return schema.Create(ctx, "sync_directions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_connection_id").Constrained().CascadeOnDelete()
		table.String("field")
		table.String("direction")
		table.TimestampsTZ()
		table.Unique("sync_connection_id", "field")
		table.Check("sync_directions_direction_check", "direction in ('both', 'in', 'out', 'none')")
	})
}
