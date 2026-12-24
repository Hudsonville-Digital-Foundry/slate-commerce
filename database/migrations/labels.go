package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createShippingLabelTables(ctx context.Context) error {
	err := schema.Alter(ctx, "locations", func(table *schema.Blueprint) { table.JSONB("address").Nullable() })
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "boxes", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		for _, side := range []string{"length", "width", "height"} {
			table.Double(side)
		}
		table.String("unit")
		table.BigInteger("weight_grams").Default(0)
		table.TimestampsTZ()
		table.Check("boxes_unit_check", "unit in ('in', 'cm')")
		table.Check("boxes_size_check", "length > 0 and width > 0 and height > 0 and weight_grams >= 0")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "shipping_labels", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().RestrictOnDelete()
		table.ForeignID("fulfillment_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("location_id").Nullable().Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("provider")
		table.String("ref").Default("")
		table.String("rate_ref")
		table.String("quote_id")
		table.String("status").Default("buying")
		table.String("refund").Default("")
		table.String("carrier")
		table.String("service").Default("")
		table.BigInteger("amount")
		table.Char("currency").Length(3)
		table.Boolean("test").Default(false)
		table.String("tracking_number").Default("")
		table.Text("tracking_url").Default("")
		table.JSONB("quantities")
		table.JSONB("parcel")
		table.Text("error").Default("")
		table.TimestampsTZ()
		table.Index("order_id")
		table.Index("fulfillment_id")
		table.Index("location_id")
		table.Index("status", "refund", "updated_at")
		table.Check("shipping_labels_status_check", "status in ('buying', 'bought', 'failed', 'voided')")
		table.Check("shipping_labels_refund_check", "refund in ('', 'requested', 'pending', 'refunded', 'rejected')")
		table.Check("shipping_labels_amount_check", "amount >= 0")
	})
}
