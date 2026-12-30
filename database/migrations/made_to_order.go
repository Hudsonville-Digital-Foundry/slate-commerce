package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addMadeToOrder lets a variant use up its stock first, and be made for the
// order after that.
func addMadeToOrder(ctx context.Context) error {
	err := schema.Alter(ctx, "variants", func(table *schema.Blueprint) {
		table.Boolean("made_to_order").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.BigInteger("made_quantity").Default(0)
	})
	if err != nil {
		return err
	}

	// stock_levels has the bundles that can be packed right now. What is made to
	// order doesn't keep a bundle from being sold, so it isn't in these numbers.
	return run(ctx, `
		create view sellable_levels as
		select l.variant_id, l.location_id, greatest(l.on_hand - l.committed, 0) as available
		from inventory_levels l
		where not exists (select 1 from bundle_items b where b.bundle_id = l.variant_id)
		union all
		select b.bundle_id, o.id, min(greatest(coalesce(l.on_hand - l.committed, 0), 0) / b.quantity)
		from bundle_items b
		join variants v on v.id = b.variant_id and v.track_inventory and not v.made_to_order
		join locations o on o.deleted_at is null
		left join inventory_levels l on l.variant_id = b.variant_id and l.location_id = o.id
		group by b.bundle_id, o.id`)
}
