package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createLotTables(ctx context.Context) error {
	err := schema.Create(ctx, "lots", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("status").Default("open")
		table.String("buyer").Default("")
		table.Text("note").Default("")
		table.BigInteger("cost").Default(0)
		table.Integer("percent").Default(100)
		table.BigInteger("price").Nullable()
		table.TimestampTZ("sold_at").Nullable()
		table.TimestampsTZ()
		table.Index("status")
		table.Check("lots_status_check", "status in ('open', 'sold')")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "lot_cards", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("lot_id").Constrained().CascadeOnDelete()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.ForeignID("location_id").Constrained().RestrictOnDelete()
		table.BigInteger("quantity")
		table.BigInteger("bought").Default(0)
		table.BigInteger("value").Nullable()
		table.TimestampsTZ()
		table.Unique("lot_id", "variant_id", "location_id")
		table.Index("variant_id")
		table.Index("location_id")
		table.Check("lot_cards_quantity_check", "quantity >= 0 and bought >= 0")
	})
}

func addLotsToTradeIns(ctx context.Context) error {
	return schema.Alter(ctx, "trade_ins", func(table *schema.Blueprint) {
		table.ForeignID("lot_id").Nullable().Constrained().NullOnDelete()
		table.Index("lot_id")
	})
}

func addOrdersToLots(ctx context.Context) error {
	return schema.Alter(ctx, "lots", func(table *schema.Blueprint) {
		table.ForeignID("order_id").Nullable().Constrained().NullOnDelete()
		table.Index("order_id")
	})
}
