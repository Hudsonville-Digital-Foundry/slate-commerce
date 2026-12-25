package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPartTables(ctx context.Context) error {
	if _, err := db.Exec(ctx, "create sequence part_order_numbers start 1001"); err != nil {
		return err
	}

	err := schema.Create(ctx, "suppliers", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("contact").Default("")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "parts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Unique().Constrained().RestrictOnDelete()
		table.ForeignID("supplier_id").Nullable().Constrained().NullOnDelete()
		table.String("supplier_sku").Default("")
		table.BigInteger("cost").Default(0)
		table.BigInteger("reorder_level").Nullable()
		table.BigInteger("reorder_quantity").Default(1)
		table.TimestampsTZ()
		table.Index("supplier_id")
		table.Check("parts_amounts_check", "cost >= 0 and reorder_level >= 0 and reorder_quantity > 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "part_orders", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("number").Unique()
		table.ForeignID("supplier_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("location_id").Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("status").Default("ordered")
		table.String("note").Default("")
		table.TimestampsTZ()
		table.Index("supplier_id")
		table.Index("status")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "part_order_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("part_order_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("quantity")
		table.BigInteger("received_quantity").Default(0)
		table.BigInteger("cost").Default(0)
		table.TimestampsTZ()
		table.Unique("part_order_id", "variant_id")
		table.Index("variant_id")
		table.Check("part_order_items_amounts_check", "quantity > 0 and received_quantity >= 0 and cost >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "repair_items", func(table *schema.Blueprint) {
		table.ForeignID("variant_id").Nullable().Constrained().RestrictOnDelete()
		table.Index("variant_id")
	})
	if err != nil {
		return err
	}

	// What a repair took from stock, because its lines are written anew each time that it is saved...
	return schema.Create(ctx, "repair_stocks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("repair_id").Constrained().RestrictOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.ForeignID("location_id").Constrained().RestrictOnDelete()
		table.BigInteger("held").Default(0)
		table.BigInteger("used").Default(0)
		table.TimestampsTZ()
		table.Unique("repair_id", "variant_id", "location_id")
		table.Index("variant_id")
		table.Check("repair_stocks_amounts_check", "held >= 0 and used >= 0")
	})
}
