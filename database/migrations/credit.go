package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createStoreCredit(ctx context.Context) error {
	// No check keeps the balance above zero: what was spent without a connection is spent...
	err := schema.Alter(ctx, "customers", func(table *schema.Blueprint) { table.BigInteger("store_credit").Default(0) })
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "refunds", func(table *schema.Blueprint) { table.Boolean("as_credit").Default(false) })
	if err != nil {
		return err
	}

	return schema.Create(ctx, "credit_entries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.BigInteger("amount")
		table.String("kind")
		table.String("note").Default("")
		table.String("key").Unique()
		table.ForeignID("order_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.TimestampTZ("happened_at")
		table.TimestampsTZ()
		table.Index("customer_id", "happened_at")
		table.Index("order_id")
	})
}
