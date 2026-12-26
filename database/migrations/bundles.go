package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createBundleTables(ctx context.Context) error {
	err := schema.Create(ctx, "bundle_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("bundle_id").References("variants").RestrictOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("quantity")
		table.Integer("position").Default(0)
		table.TimestampsTZ()
		table.Unique("bundle_id", "variant_id")
		table.Index("variant_id")
		table.Check("bundle_items_quantity_check", "quantity > 0")
		table.Check("bundle_items_itself_check", "bundle_id <> variant_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "order_item_components", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_item_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.String("title")
		table.String("variant_title").Default("")
		table.String("sku").Default("")
		table.BigInteger("quantity")
		table.TimestampsTZ()
		table.Unique("order_item_id", "variant_id")
		table.Index("variant_id")
		table.Check("order_item_components_quantity_check", "quantity > 0")
	})
	if err != nil {
		return err
	}

	// One line of an order can take several products from the same shelf now...
	err = schema.Alter(ctx, "allocations", func(table *schema.Blueprint) {
		table.DropUnique("allocations_order_item_id_location_id_unique")
		table.Unique("order_item_id", "variant_id", "location_id")
	})
	if err != nil {
		return err
	}

	// A bundle has no stock of its own. There are as many at a location as its
	// contents there can fill.
	_, err = db.Exec(ctx, `
		create view stock_levels as
		select l.variant_id, l.location_id, l.on_hand, l.committed, l.updated_at, false as bundled
		from inventory_levels l
		where not exists (select 1 from bundle_items b where b.bundle_id = l.variant_id)
		union all
		select b.bundle_id, o.id, min(greatest(coalesce(l.on_hand - l.committed, 0), 0) / b.quantity), 0::bigint,
			greatest(max(l.updated_at), max(b.updated_at)), true
		from bundle_items b
		join variants v on v.id = b.variant_id and v.track_inventory
		join locations o on o.deleted_at is null
		left join inventory_levels l on l.variant_id = b.variant_id and l.location_id = o.id
		group by b.bundle_id, o.id`)

	return err
}
