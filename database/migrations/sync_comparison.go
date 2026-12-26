package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createSyncComparisonTables(ctx context.Context) error {
	err := schema.Create(ctx, "sync_distinct_products", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_product_id").Constrained().CascadeOnDelete()
		table.ForeignID("other_product_id").References("sync_products").CascadeOnDelete()
		table.TimestampsTZ()
		table.Unique("sync_product_id", "other_product_id")
		table.Index("other_product_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "sync_differences", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sync_record_id").Constrained().CascadeOnDelete()
		table.ForeignID("sync_place_id").Nullable().Constrained().CascadeOnDelete()
		table.String("field")
		table.Text("wanted").Default("")
		table.Text("found").Default("")
		table.TimestampTZ("started_at").Index()
		table.TimestampTZ("ended_at").Nullable().Index()
		table.TimestampsTZ()
		table.Index("sync_record_id")
		table.Index("sync_place_id")
	})
	if err != nil {
		return err
	}

	for _, statement := range []string{
		"create unique index sync_differences_open_index on sync_differences (sync_record_id, coalesce(sync_place_id, 0), field) where ended_at is null",
		"create index sync_variants_short_barcode_index on sync_variants (ltrim(lower(fields->>'barcode'), '0'))",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}
