package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createTradeInTables(ctx context.Context) error {
	if _, err := db.Exec(ctx, "create sequence trade_in_numbers start 1001"); err != nil {
		return err
	}

	err := schema.Create(ctx, "trade_ins", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("number").Unique()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.ForeignID("location_id").Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("status").Default("offered")
		table.Char("currency").Length(3)
		table.String("payout").Default("")
		table.BigInteger("total").Default(0)
		table.Text("note").Default("")
		table.TimestampTZ("decided_at").Nullable()
		table.TimestampsTZ()
		table.Index("customer_id")
		table.Index("location_id")
		table.Index("status", "created_at")
		table.Check("trade_ins_status_check", "status in ('offered', 'accepted', 'declined')")
		table.Check("trade_ins_payout_check", "payout in ('', 'cash', 'credit', 'check')")
		table.Check("trade_ins_total_check", "total >= 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "trade_in_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("trade_in_id").Constrained().CascadeOnDelete()
		table.String("key").Unique()
		table.ForeignID("variant_id").Nullable().Constrained().RestrictOnDelete()
		table.String("title")
		table.String("product_type").Default("")
		table.String("condition").Default("")
		table.BigInteger("quantity")
		table.BigInteger("price").Default(0)
		table.BigInteger("cash").Default(0)
		table.BigInteger("credit").Default(0)
		table.Integer("position").Default(0)
		table.TimestampsTZ()
		table.Index("trade_in_id")
		table.Index("variant_id")
		table.Check("trade_in_items_quantity_check", "quantity > 0")
		table.Check("trade_in_items_amounts_check", "price >= 0 and cash >= 0 and credit >= 0")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "trade_in_rates", func(table *schema.Blueprint) {
		table.ID()
		table.String("product_type").Default("")
		table.String("condition").Default("")
		table.BigInteger("minimum_price").Default(0)
		table.BigInteger("minimum_stock").Default(0)
		table.Integer("cash_ppm")
		table.Integer("credit_ppm")
		table.TimestampsTZ()
		table.Unique("product_type", "condition", "minimum_price", "minimum_stock")
	})
}
