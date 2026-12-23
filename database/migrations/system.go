package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSystemTables(ctx context.Context) error {
	err := schema.Create(ctx, "system_processes", func(table *schema.Blueprint) {
		table.ID()
		table.String("host")
		table.String("kind")
		table.Timestamp("started_at")
		table.Timestamp("seen_at").Index()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "system_samples", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("system_process_id").Constrained().CascadeOnDelete()
		table.Double("cpu").Nullable()
		table.Double("cpu_limit").Nullable()
		table.Double("own_cpu").Nullable()
		table.BigInteger("memory").Nullable()
		table.BigInteger("memory_limit").Nullable()
		table.BigInteger("own_memory").Nullable()
		table.BigInteger("disk").Nullable()
		table.BigInteger("disk_limit").Nullable()
		table.Timestamp("created_at").Index()
		table.Index("system_process_id", "id")
	})
}
