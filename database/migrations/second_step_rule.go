package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addSecondStepRule is on the first store, because accounts are for all of them.
func addSecondStepRule(ctx context.Context) error {
	return schema.Alter(ctx, "stores", func(table *schema.Blueprint) {
		table.Boolean("staff_need_second_step").Default(false)
	})
}
