package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTipsToOrders(ctx context.Context) error {
	return schema.Alter(ctx, "orders", func(table *schema.Blueprint) { table.BigInteger("tip_total").Default(0) })
}
