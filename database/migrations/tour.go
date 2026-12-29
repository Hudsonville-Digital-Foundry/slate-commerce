package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addTourToUsers(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		// Null until someone answers the welcome...
		table.JSONB("tour").Nullable()
	})
	if err != nil {
		return err
	}

	// People who already work here get the news of the update instead.
	_, err = db.Exec(ctx, "update users set tour = '{}' where invited_at is null")

	return err
}
