package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addFailingSinceToSyncConnections(ctx context.Context) error {
	return schema.Alter(ctx, "sync_connections", func(table *schema.Blueprint) {
		table.TimestampTZ("failing_since").Nullable()
		table.TimestampTZ("failure_told_at").Nullable()
	})
}
