package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCardScansTable(ctx context.Context) error {
	return schema.Create(ctx, "card_scans", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("store_id").Default(1).Constrained().RestrictOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("lot_id").Nullable().Constrained().CascadeOnDelete()
		table.String("key").Unique()
		table.Text("photo").Default("")
		table.JSONB("card").Nullable()
		table.JSONB("others").Default("[]")
		table.JSONB("quote").Nullable()
		table.Text("note").Default("")
		table.Text("problem").Default("")
		table.String("condition").Default("")
		table.String("finish").Default("")
		table.String("grader").Default("")
		table.String("grade").Default("")
		table.String("cert_number").Default("")
		table.BigInteger("quantity").Default(1)
		table.BigInteger("price").Nullable()
		table.TimestampsTZ()
		table.Index("user_id", "store_id")
		table.Index("store_id")
		table.Index("lot_id")
	})
}
