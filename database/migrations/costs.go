package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addCosts(ctx context.Context) error {
	for _, name := range []string{"variants", "order_items"} {
		err := schema.Alter(ctx, name, func(table *schema.Blueprint) {
			table.BigInteger("cost").Nullable()
		})
		if err != nil {
			return err
		}
	}

	return nil
}
