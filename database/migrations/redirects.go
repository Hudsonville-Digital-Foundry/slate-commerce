package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRedirectsTable(ctx context.Context) error {
	return schema.Create(ctx, "redirects", func(table *schema.Blueprint) {
		table.ID()
		table.Text("path").Unique()
		table.Text("target")
		table.Integer("parts")
		table.Integer("wildcards").Default(0).Index()
		table.Timestamps()
	})
}
