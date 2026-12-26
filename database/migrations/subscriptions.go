package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSubscriptionTables(ctx context.Context) error {
	err := schema.Create(ctx, "subscription_plans", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("unit")
		table.Integer("count")
		table.BigInteger("percent_off").Default(0)
		table.Boolean("active").Default(true)
		table.TimestampTZ("deleted_at").Nullable()
		table.TimestampsTZ()
		table.Check("subscription_plans_unit_check", "unit in ('day', 'week', 'month', 'year')")
		table.Check("subscription_plans_count_check", "count between 1 and 365")
		table.Check("subscription_plans_percent_off_check", "percent_off between 0 and 9900")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "product_subscription_plan", func(table *schema.Blueprint) {
		table.ForeignID("product_id").Constrained().CascadeOnDelete()
		table.ForeignID("subscription_plan_id").Constrained().CascadeOnDelete()
		table.Primary("product_id", "subscription_plan_id")
		table.Index("subscription_plan_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "subscriptions", func(table *schema.Blueprint) {
		table.ID()
		belongsToStore(table)
		table.String("token").Unique()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		// The order that it started with...
		table.ForeignID("order_id").Constrained().RestrictOnDelete()
		table.ForeignID("subscription_plan_id").Constrained().RestrictOnDelete()
		table.String("email")
		table.String("status").Default("active")
		table.String("unit")
		table.Integer("count")
		table.Char("currency").Length(3)
		table.Boolean("taxes_included").Default(false)
		table.JSONB("address")
		table.String("shipping_rate_id").Default("")
		table.String("provider")
		table.String("card").Default("")
		table.String("card_label").Default("")
		table.String("card_session").Default("")
		table.TimestampTZ("card_asked_at").Nullable()
		table.TimestampTZ("anchor_at")
		table.TimestampTZ("next_at")
		table.TimestampTZ("try_at").Nullable()
		table.TimestampTZ("noticed_for").Nullable()
		table.Integer("attempts").Default(0)
		table.String("trouble").Default("")
		table.Text("problem").Default("")
		table.TimestampTZ("canceled_at").Nullable()
		table.TimestampsTZ()
		table.Unique("order_id", "subscription_plan_id")
		table.Index("customer_id")
		table.Index("subscription_plan_id")
		table.Index("status", "next_at")
		table.Check("subscriptions_status_check", "status in ('active', 'paused', 'canceled')")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "subscription_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("subscription_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("quantity")
		table.BigInteger("price")
		table.JSONB("properties").Default("[]")
		table.TimestampsTZ()
		table.Index("subscription_id")
		table.Index("variant_id")
		table.Check("subscription_items_amounts_check", "quantity > 0 and price >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "subscription_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("subscription_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Text("body")
		table.TimestampsTZ()
		table.Index("subscription_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.Boolean("subscription_only").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "cart_items", func(table *schema.Blueprint) {
		table.ForeignID("subscription_plan_id").Nullable().Constrained().NullOnDelete()
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.JSONB("plan").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.ForeignID("subscription_id").Nullable().Constrained().RestrictOnDelete()
		table.Index("subscription_id")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "payments", func(table *schema.Blueprint) {
		table.String("card").Default("")
	})
	if err != nil {
		return err
	}

	// The same thing can be in a cart once and as a subscription...
	return run(ctx,
		"drop index cart_items_line_unique",
		"create unique index cart_items_line_unique on cart_items (cart_id, variant_id, md5(properties::text), coalesce(subscription_plan_id, 0))",
	)
}
