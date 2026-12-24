package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createRewardTables(ctx context.Context) error {
	// It goes below zero when an order is refunded after its points were spent...
	err := schema.Alter(ctx, "customers", func(table *schema.Blueprint) { table.BigInteger("points").Default(0) })
	if err != nil {
		return err
	}

	// Sales in person are matched by phone when there is no email address...
	_, err = db.Exec(ctx, `create index customers_phone_digits_index on customers (right(regexp_replace(phone, '\D', '', 'g'), 10)) where phone <> ''`)
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "reward_programs", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("rate_milli")
		table.TimestampTZ("starts_at")
		table.JSONB("skipped_connections").Default("[]")
		table.TimestampsTZ()
		table.Check("reward_programs_rate_check", "rate_milli >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "rewards", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("points")
		table.BigInteger("amount").Default(0)
		table.Boolean("active").Default(true)
		table.TimestampsTZ()
		table.Check("rewards_points_check", "points > 0 and amount >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "points_entries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.BigInteger("points")
		table.String("kind")
		table.String("note").Default("")
		table.String("key").Unique()
		table.ForeignID("order_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("reward_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.TimestampTZ("happened_at")
		table.TimestampsTZ()
		table.Index("customer_id", "happened_at")
		table.Index("order_id")
		table.Index("reward_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "reward_orders", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Unique().Constrained().CascadeOnDelete()
		table.BigInteger("rate_milli")
		table.TimestampTZ("seen_at")
		table.TimestampsTZ()
	})
}
