package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createRepairTables(ctx context.Context) error {
	if _, err := db.Exec(ctx, "create sequence repair_numbers start 1001"); err != nil {
		return err
	}

	err := schema.Create(ctx, "repairs", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("number").Unique()
		table.String("token").Unique()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.ForeignID("location_id").Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("technician_id").Nullable().References("users").NullOnDelete()
		table.String("status").Default("received")
		table.String("device")
		table.String("serial").Default("")
		table.String("belongings").Default("")
		table.Text("problem").Default("")
		table.Text("note").Default("")
		table.TimestampTZ("due_at").Nullable()
		table.Char("currency").Length(3)
		table.BigInteger("deposit").Default(0)
		table.BigInteger("tax_total").Default(0)
		table.Boolean("tax_pending").Default(false)
		table.String("tax_provider").Default("")
		table.String("tax_reference").Default("")
		table.Boolean("tax_estimated").Default(false)
		table.BigInteger("approved_total").Nullable()
		table.TimestampTZ("approved_at").Nullable()
		table.TimestampsTZ()
		table.Index("customer_id")
		table.Index("location_id")
		table.Index("status", "created_at")
		table.Check("repairs_deposit_check", "deposit >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "repair_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("repair_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("title")
		table.BigInteger("quantity")
		table.BigInteger("price")
		table.Boolean("taxable").Default(false)
		table.BigInteger("tax").Default(0)
		table.JSONB("taxes").Default("[]")
		table.Integer("position").Default(0)
		table.TimestampsTZ()
		table.Index("repair_id")
		table.Check("repair_items_amounts_check", "quantity > 0 and price >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "repair_payments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("repair_id").Constrained().RestrictOnDelete()
		table.ForeignID("order_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("method")
		table.BigInteger("amount")
		table.String("note").Default("")
		table.String("key").Unique()
		table.TimestampTZ("paid_at")
		table.TimestampsTZ()
		table.Index("repair_id")
		table.Index("order_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "repair_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("repair_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Text("body")
		table.TimestampsTZ()
		table.Index("repair_id")
	})
	if err != nil {
		return err
	}

	// The orders that customers pay for a repair with...
	return schema.Create(ctx, "repair_orders", func(table *schema.Blueprint) {
		table.ForeignID("order_id").Primary().Constrained().CascadeOnDelete()
		table.ForeignID("repair_id").Constrained().CascadeOnDelete()
		table.Index("repair_id")
	})
}
