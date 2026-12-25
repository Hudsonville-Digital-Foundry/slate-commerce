package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createRepairGuideTables holds what only staff may read of a guide. The text
// itself is an article.
func createRepairGuideTables(ctx context.Context) error {
	err := schema.Create(ctx, "repair_guides", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("article_id").Unique().Constrained().CascadeOnDelete()
		table.String("device").Default("")
		table.String("fault").Default("")
		table.String("labor_title").Default("")
		table.BigInteger("labor_price").Default(0)
		table.BigInteger("labor_minutes").Default(0)
		table.Text("note").Default("")
		table.TimestampsTZ()
		table.Check("repair_guides_labor_check", "labor_price >= 0 and labor_minutes >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "repair_guide_parts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("repair_guide_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("quantity")
		table.Integer("position").Default(0)
		table.TimestampsTZ()
		table.Unique("repair_guide_id", "variant_id")
		table.Index("variant_id")
		table.Check("repair_guide_parts_quantity_check", "quantity > 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "repair_guide_uses", func(table *schema.Blueprint) {
		table.ForeignID("repair_guide_id").Constrained().CascadeOnDelete()
		table.ForeignID("repair_id").Constrained().CascadeOnDelete()
		table.Primary("repair_guide_id", "repair_id")
		table.Index("repair_id")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "repairs", func(table *schema.Blueprint) {
		table.Text("findings").Default("")
	})
}
