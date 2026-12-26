package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addUnclearToSyncRecords(ctx context.Context) error {
	err := schema.Alter(ctx, "sync_records", func(table *schema.Blueprint) {
		table.String("unclear").Default("")
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "create index sync_records_unclear_index on sync_records (sync_variant_id) where unclear <> ''")

	return err
}
