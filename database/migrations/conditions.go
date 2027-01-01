package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// addConditionToProducts also marks what came in over the counter without a
// condition. With one, the product has an option that says it.
func addConditionToProducts(ctx context.Context) error {
	err := schema.Alter(ctx, "products", func(table *schema.Blueprint) {
		table.String("condition").Default("")
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `update products set condition = 'used' where id in (
		select v.product_id from variants v join consignment_items i on i.variant_id = v.id where i.condition = ''
		union
		select v.product_id from variants v join trade_in_items i on i.variant_id = v.id join trade_ins t on t.id = i.trade_in_id
			where i.condition = '' and v.sku = t.number || '-' || (i.position + 1)
	)`)

	return err
}
