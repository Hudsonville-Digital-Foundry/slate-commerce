package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createEmailAccountsTable is for how email leaves the installation. All stores
// share it, and without a row the server's settings count.
func createEmailAccountsTable(ctx context.Context) error {
	return schema.Create(ctx, "email_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("purpose").Unique()
		table.String("service").Default("")
		table.String("sender").Default("")
		table.Text("settings")
		table.TimestampsTZ()
	})
}
