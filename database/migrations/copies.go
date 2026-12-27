package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addOneOfAKindVariants(ctx context.Context) error {
	err := schema.Alter(ctx, "variants", func(table *schema.Blueprint) {
		table.Boolean("one_of_a_kind").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "variant_photos", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Constrained().CascadeOnDelete()
		table.ForeignID("stored_image_id").Constrained().CascadeOnDelete()
		table.String("alt").Default("")
		table.Integer("position").Default(0)
		table.TimestampsTZ()
		table.Index("variant_id")
		table.Index("stored_image_id")
	})
	if err != nil {
		return err
	}

	return run(ctx, "update variants set one_of_a_kind = true where track_inventory and id in (select variant_id from card_variants where grader <> '')")
}

func createCopyAlertsTable(ctx context.Context) error {
	err := schema.Create(ctx, "copy_alerts", func(table *schema.Blueprint) {
		table.ID()
		belongsToStore(table)
		table.String("email")
		table.ForeignID("product_id").Constrained().RestrictOnDelete()
		table.String("condition").Default("")
		table.String("grader").Default("")
		// Half grades exist, so this is ten times the grade...
		table.Integer("minimum_grade").Default(0)
		table.TimestampTZ("notified_at").Nullable()
		table.TimestampsTZ()
		table.Index("product_id")
		table.Index("created_at")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create unique index copy_alerts_waiting_unique on copy_alerts (store_id, product_id, email, condition, grader, minimum_grade) where notified_at is null",
		"create index copy_alerts_email_index on copy_alerts (email) where notified_at is null",
	)
}
