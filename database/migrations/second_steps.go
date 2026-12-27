package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createSecondStepTables is for staff who also need a code to sign in.
func createSecondStepTables(ctx context.Context) error {
	err := schema.Create(ctx, "second_steps", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Unique().Constrained().CascadeOnDelete()
		table.Text("secret").Nullable()
		table.Text("new_secret").Nullable()
		table.BigInteger("last_step").Default(0)
		table.String("phone").Default("")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "backup_codes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("hash").Unique()
		table.TimestampsTZ()
		table.Index("user_id")
	})
}
