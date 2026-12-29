package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addNewsSeenToUsers(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		// Null until someone signs in for the first time...
		table.String("news_seen").Nullable()
	})
	if err != nil {
		return err
	}

	// Nobody kept what the staff of an existing store saw. Version beta.11 is the
	// first that shows news, and what beta.10 brought is still new then.
	_, err = db.Exec(ctx, "update users set news_seen = 'v0.1.0-beta.9' where invited_at is null")

	return err
}
