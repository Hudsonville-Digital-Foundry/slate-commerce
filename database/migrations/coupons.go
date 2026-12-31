package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addLimitsToDiscountsAndRewards lets both be about some products only, and
// makes room for coupons that customers get for their points.
func addLimitsToDiscountsAndRewards(ctx context.Context) error {
	for _, name := range []string{"discounts", "rewards"} {
		err := schema.Alter(ctx, name, func(table *schema.Blueprint) {
			// Products, tags, and collections. An empty list means everything...
			table.JSONB("applies_to").Default("[]")
			// The most that an item can cost, and that comes off in all. Zero is no limit...
			table.BigInteger("highest_price").Default(0)
			table.BigInteger("most_off").Default(0)
		})
		if err != nil {
			return err
		}
	}

	err := schema.Alter(ctx, "rewards", func(table *schema.Blueprint) {
		table.String("kind").Default("amount")
		table.BigInteger("percent_off").Default(0)
		table.Check("rewards_kind_check", "kind in ('amount', 'percentage', 'free_item')")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "discounts", func(table *schema.Blueprint) {
		// Set for a coupon that only one customer can use...
		table.ForeignID("customer_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("points_entry_id").Nullable().References("points_entries").NullOnDelete()
		table.Index("customer_id")
		table.Index("points_entry_id")
	})
	if err != nil {
		return err
	}

	return run(ctx, `alter table discounts drop constraint discounts_kind_check, add constraint discounts_kind_check
		check (kind in ('percentage', 'fixed_amount', 'free_shipping', 'free_item'))`)
}
