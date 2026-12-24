package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createConsignmentTables(ctx context.Context) error {
	for _, sequence := range []string{"consignment_numbers", "consignment_payout_numbers"} {
		if _, err := db.Exec(ctx, "create sequence "+sequence+" start 1001"); err != nil {
			return err
		}
	}

	err := schema.Create(ctx, "consignments", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("number").Unique()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.ForeignID("location_id").Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Char("currency").Length(3)
		table.Integer("waiting_days").Default(0)
		table.TimestampTZ("ends_at")
		table.Text("note").Default("")
		table.TimestampsTZ()
		table.Index("customer_id")
		table.Index("location_id")
		table.Index("ends_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "consignment_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("consignment_id").Constrained().RestrictOnDelete()
		table.String("key").Unique()
		table.ForeignID("variant_id").Unique().Constrained().RestrictOnDelete()
		table.String("title")
		table.String("product_type").Default("")
		table.String("condition").Default("")
		table.BigInteger("quantity")
		table.BigInteger("price")
		table.Integer("share_ppm")
		table.BigInteger("sold_quantity").Default(0)
		table.BigInteger("returned_quantity").Default(0)
		table.Integer("position").Default(0)
		table.TimestampsTZ()
		table.Index("consignment_id")
		table.Check("consignment_items_quantity_check", "quantity > 0 and returned_quantity >= 0")
		table.Check("consignment_items_share_check", "share_ppm between 0 and 1000000")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "consignment_payouts", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("number").Unique()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("method")
		table.Char("currency").Length(3)
		table.BigInteger("amount")
		table.String("note").Default("")
		table.TimestampTZ("paid_at")
		table.TimestampsTZ()
		table.Index("customer_id")
		table.Check("consignment_payouts_method_check", "method in ('cash', 'credit', 'check')")
		table.Check("consignment_payouts_amount_check", "amount > 0")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "consignment_entries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().RestrictOnDelete()
		table.ForeignID("consignment_item_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("order_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("consignment_payout_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("kind")
		table.BigInteger("quantity").Default(0)
		table.BigInteger("amount")
		table.String("note").Default("")
		table.String("key").Unique()
		table.TimestampTZ("payable_at")
		table.TimestampTZ("happened_at")
		table.TimestampsTZ()
		table.Index("customer_id", "happened_at")
		table.Index("consignment_item_id")
		table.Index("order_id")
		table.Index("consignment_payout_id")
	})
	if err != nil {
		return err
	}

	// When the sales in an order were last looked at...
	return schema.Create(ctx, "consignment_orders", func(table *schema.Blueprint) {
		table.ForeignID("order_id").Primary().Constrained().CascadeOnDelete()
		table.TimestampTZ("seen_at")
	})
}
